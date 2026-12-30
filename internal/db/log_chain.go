// SPDX-License-Identifier: MIT

package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The hash chain of the class audit (T-134, ADR-41, migrations 120 and 126): every entry of the class carries its place
// in the chain of its tenant, its time of the chain and a hash over the hash before it, its place, its own time, its time
// of the chain and the hash of its other fields. The database links an entry when its transaction commits and stamps it
// then, never earlier than the place before; the retention and the walk count its age from that stamp, not from the
// time whoever wrote it set. What the retention deletes leaves its place, its times and the hash of its fields behind,
// so the walk sees a deletion outside the retention, and one younger than any retention allows. Whoever can write the
// database can also write a new chain: the head the check names is what an operator keeps outside to see that.

// chainLink is the hash of a place, as audit_link computes it in the database.
func chainLink(prev []byte, seq int64, at, chained time.Time, content []byte) []byte {
	h := sha256.New()
	h.Write(prev)
	h.Write([]byte(strconv.FormatInt(seq, 10) + "|" + strconv.FormatInt(at.UnixMicro(), 10) + "|" + strconv.FormatInt(chained.UnixMicro(), 10) + "|"))
	h.Write(content)
	return h.Sum(nil)
}

// deleteAudit deletes the entries of the class audit that where selects (with args from $1 on), in one transaction with
// the chain: each leaves its place, its times and the hash of its fields behind, and a run of such places from the start of
// the chain folds into its anchor. It returns how many entries went.
func (db *DB) deleteAudit(ctx context.Context, where string, args ...any) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// The row of the chain is locked first, as the commit of an entry locks it: nothing joins while this runs.
		if _, err := tx.Exec(ctx, `INSERT INTO audit_chain DEFAULT VALUES ON CONFLICT (tenant) DO NOTHING`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM audit_chain FOR UPDATE`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `WITH gone AS (DELETE FROM audit_log WHERE class = 'audit' AND `+where+`
				RETURNING chain_seq, at, chained_at, audit_content(tenant, id, actor, via, action, object, detail) AS content),
			behind AS (INSERT INTO audit_chain_gone (seq, at, chained, content) SELECT chain_seq, at, chained_at, content FROM gone WHERE chain_seq IS NOT NULL)
			SELECT count(*) FROM gone`, args...).Scan(&n); err != nil {
			return err
		}
		// The places left from the start of the chain on fold into its anchor, which keeps what its hash was made of.
		_, err := tx.Exec(ctx, `WITH RECURSIVE run AS (
				SELECT anchor_seq AS seq, anchor_hash AS hash, anchor_prev AS prev, anchor_at AS stamp, anchor_chained AS chained,
					anchor_content AS content FROM audit_chain
				UNION ALL SELECT g.seq, audit_link(run.hash, g.seq, g.at, g.chained, g.content), run.hash, g.at, g.chained, g.content
				FROM audit_chain_gone g JOIN run ON g.seq = run.seq + 1),
			tip AS (SELECT * FROM run ORDER BY seq DESC LIMIT 1),
			folded AS (DELETE FROM audit_chain_gone WHERE seq <= (SELECT seq FROM tip))
			UPDATE audit_chain SET anchor_seq = tip.seq, anchor_hash = tip.hash, anchor_prev = tip.prev, anchor_at = tip.stamp,
				anchor_chained = tip.chained, anchor_content = tip.content FROM tip`)
		return err
	})
	return n, err
}

// ChainCheck is what a walk of the chain of the class audit found.
type ChainCheck struct {
	// Entries is how many entries of the class are there, Gone how many places the retention left.
	Entries, Gone int
	// HeadSeq and HeadHash are the newest place of the chain and its hash, to keep outside and compare later.
	HeadSeq  int64
	HeadHash string
	// Problems names each break: an entry deleted or changed outside the retention, an end cut off.
	Problems []string
}

// Head is the head of the chain the walk found, to keep outside the database and give to the next walk.
func (c ChainCheck) Head() ChainHead {
	h, _ := hex.DecodeString(c.HeadHash)
	return ChainHead{Seq: c.HeadSeq, Hash: h}
}

// ChainHead is a place of the chain of the class audit and its hash, as a walk names its head: "<place>:<hash in
// hex>", "0:" for a chain without a place. Kept outside the database and given to a later walk, it shows what whoever
// can write the database could otherwise hide: a chain written anew, or entries younger than any retention deleted and
// folded into the anchor with a place dated back after them (M12, ADR-41).
type ChainHead struct {
	Seq  int64
	Hash []byte
}

// ErrChainHead is a head that is not "<place>:<hash>" as a walk names it.
var ErrChainHead = errors.New(`a head of the chain is "<place>:<hash>" as underdoc log check names it, "0:" for none`)

// ParseChainHead reads a head as String writes it.
func ParseChainHead(s string) (ChainHead, error) {
	place, hash, ok := strings.Cut(strings.TrimSpace(s), ":")
	seq, err := strconv.ParseInt(place, 10, 64)
	if !ok || err != nil || seq < 0 {
		return ChainHead{}, ErrChainHead
	}
	h, err := hex.DecodeString(hash)
	if err != nil || (seq == 0) != (len(h) == 0) || (seq > 0 && len(h) != sha256.Size) {
		return ChainHead{}, ErrChainHead
	}
	return ChainHead{Seq: seq, Hash: h}, nil
}

// String is the head as a walk names it and ParseChainHead reads it.
func (h ChainHead) String() string {
	return strconv.FormatInt(h.Seq, 10) + ":" + hex.EncodeToString(h.Hash)
}

// CheckLogChain walks the chain of the class audit of the tenant of ctx, from its anchor to its head, as it is at one
// moment. A place the retention left, or the anchor, whose time of the chain is younger at now than the shortest
// retention of the class is a deletion outside the retention, and a time of the chain that goes back is a break. With kept, a head an earlier walk named, the chain must still hold that place with
// that hash: alive, left by the retention or as the anchor itself; past the head of the chain it was cut off, folded
// into the anchor it was deleted outside the retention, provided the head was kept less than the shortest retention
// ago (the walk cannot tell when it was kept).
func (db *DB) CheckLogChain(ctx context.Context, now time.Time, kept *ChainHead) (ChainCheck, error) {
	var out ChainCheck
	young := now.AddDate(0, 0, -LogClasses[1].MinDays)
	err := pgx.BeginTxFunc(ctx, db.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var anchorSeq, lastSeq int64
		anchorHash, lastHash := []byte{}, []byte{}
		var anchorPrev, anchorContent []byte
		var anchorAt, anchorChained, lastChained *time.Time
		err := tx.QueryRow(ctx, `SELECT anchor_seq, anchor_hash, anchor_prev, anchor_at, anchor_chained, anchor_content, last_seq, last_hash, last_chained FROM audit_chain`).
			Scan(&anchorSeq, &anchorHash, &anchorPrev, &anchorAt, &anchorChained, &anchorContent, &lastSeq, &lastHash, &lastChained)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out.HeadSeq, out.HeadHash = lastSeq, hex.EncodeToString(lastHash)
		// A time of the chain ahead of the clock (N14 of review round 10): every later entry takes it, so the retention
		// of the class holds them that much too long. The clock is the later of now and the database's own.
		var clock time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&clock); err != nil {
			return err
		}
		ahead := aheadOf(now, clock)
		aheadNamed := false
		nameAhead := func(where string, at time.Time) {
			if !aheadNamed && at.After(ahead) {
				aheadNamed = true
				out.Problems = append(out.Problems, fmt.Sprintf("the time of the chain %s is %s, ahead of the clock: every entry after it takes that time, and the retention of the class holds it that much too long",
					where, at.UTC().Format(time.RFC3339)))
			}
		}
		if anchorChained != nil {
			nameAhead(fmt.Sprintf("at the start of the chain, place %d,", anchorSeq), *anchorChained)
		}
		switch {
		case anchorSeq == 0 && len(anchorHash) != 0:
			out.Problems = append(out.Problems, "the start of the chain was changed")
		case anchorSeq > 0 && (anchorAt == nil || anchorChained == nil || !bytes.Equal(chainLink(anchorPrev, anchorSeq, *anchorAt, *anchorChained, anchorContent), anchorHash)):
			out.Problems = append(out.Problems, fmt.Sprintf("the start of the chain at place %d was changed", anchorSeq))
		case anchorSeq > 0 && anchorChained.After(young):
			out.Problems = append(out.Problems, fmt.Sprintf("the entries up to place %d were deleted outside the retention", anchorSeq))
		}
		// The head kept outside: past the head, folded or the anchor itself is told here, any other place in the walk.
		keptSeen := kept == nil
		if kept != nil {
			keptSeen = kept.Seq > lastSeq || kept.Seq <= anchorSeq
			switch {
			case kept.Seq > lastSeq:
				out.Problems = append(out.Problems, fmt.Sprintf("the head kept outside, place %d, is past the head of the chain at place %d: its end was cut off or the chain was written anew", kept.Seq, lastSeq))
			case kept.Seq < anchorSeq:
				out.Problems = append(out.Problems, fmt.Sprintf("the head kept outside, place %d, was folded into the start of the chain at place %d: entries were deleted outside the retention, unless the head was kept more than %d days ago",
					kept.Seq, anchorSeq, LogClasses[1].MinDays))
			case kept.Seq == anchorSeq && !bytes.Equal(anchorHash, kept.Hash):
				out.Problems = append(out.Problems, fmt.Sprintf("the start of the chain at place %d is not the head kept outside", anchorSeq))
			}
		}
		var unchained int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE class = 'audit' AND chain_seq IS NULL`).Scan(&unchained); err != nil {
			return err
		}
		if unchained > 0 {
			out.Problems = append(out.Problems, fmt.Sprintf("%d entries of the class audit are not in the chain", unchained))
		}
		// The places in order: the entries with the hash written, and the places the retention left; each with its
		// times and the hash of its fields as they are now.
		rows, err := tx.Query(ctx, `SELECT chain_seq, id, chain_hash, at, chained_at, audit_content(tenant, id, actor, via, action, object, detail)
			FROM audit_log WHERE chain_seq IS NOT NULL
			UNION ALL SELECT seq, 0, NULL, at, chained, content FROM audit_chain_gone ORDER BY 1`)
		if err != nil {
			return err
		}
		type place struct {
			seq, id         int64
			stored, content []byte
			at              time.Time
			chained         *time.Time
		}
		places, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (place, error) {
			var p place
			err := row.Scan(&p.seq, &p.id, &p.stored, &p.at, &p.chained, &p.content)
			return p, err
		})
		if err != nil {
			return err
		}
		// known tells that the hash before is known: after a gap it is not, until an entry gives it again.
		prevSeq, prevHash, known := anchorSeq, anchorHash, true
		// The time of the chain never goes back from one place to the next, from the anchor on.
		prevChained := anchorChained
		for _, p := range places {
			live := p.stored != nil
			if live {
				out.Entries++
			} else {
				out.Gone++
			}
			switch {
			case p.seq <= prevSeq:
				out.Problems = append(out.Problems, fmt.Sprintf("place %d is before the start of the chain or twice", p.seq))
				continue
			case p.seq > prevSeq+1:
				out.Problems = append(out.Problems, gap(prevSeq+1, p.seq-1)+" outside the retention")
				known = false
			}
			var chained time.Time
			if p.chained == nil {
				out.Problems = append(out.Problems, fmt.Sprintf("the entry at place %d has no time of the chain", p.seq))
			} else {
				chained = *p.chained
				if prevChained != nil && chained.Before(*prevChained) {
					out.Problems = append(out.Problems, fmt.Sprintf("the time of the chain goes back at place %d", p.seq))
				}
				nameAhead(fmt.Sprintf("at place %d", p.seq), chained)
				prevChained = p.chained
			}
			want := chainLink(prevHash, p.seq, p.at, chained, p.content)
			switch {
			case live:
				if known && !bytes.Equal(want, p.stored) {
					out.Problems = append(out.Problems, fmt.Sprintf("the entry at place %d (id %d) was changed", p.seq, p.id))
				}
				prevHash, known = p.stored, true
			default:
				if chained.After(young) {
					out.Problems = append(out.Problems, fmt.Sprintf("the entry at place %d was deleted outside the retention, younger than any retention", p.seq))
				}
				prevHash = want
			}
			if !keptSeen && p.seq == kept.Seq {
				keptSeen = true
				switch {
				case !live && !known:
					out.Problems = append(out.Problems, fmt.Sprintf("the head kept outside, place %d, follows a gap and cannot be confirmed", p.seq))
				case !bytes.Equal(prevHash, kept.Hash):
					out.Problems = append(out.Problems, fmt.Sprintf("the entry at place %d is not the head kept outside", p.seq))
				}
			}
			prevSeq = p.seq
		}
		if !keptSeen {
			out.Problems = append(out.Problems, fmt.Sprintf("the head kept outside, place %d, is gone without a trace", kept.Seq))
		}
		// Set ahead at the head, the next entry takes it before any place shows it.
		if lastChained != nil {
			nameAhead(fmt.Sprintf("at the head of the chain, place %d,", lastSeq), *lastChained)
		}
		switch {
		case prevSeq < lastSeq:
			out.Problems = append(out.Problems, gap(prevSeq+1, lastSeq)+" at the end of the chain")
		case prevSeq > lastSeq:
			out.Problems = append(out.Problems, fmt.Sprintf("the chain goes on past its head %d to %d", lastSeq, prevSeq))
		case known && !bytes.Equal(prevHash, lastHash):
			out.Problems = append(out.Problems, fmt.Sprintf("the entry at place %d is not the head the chain wrote", prevSeq))
		}
		return nil
	})
	return out, err
}

// chainAhead is how far a time of the chain may lie after the clock before the walk names it (N14 of review round 10).
// The time of the chain is the clock of the database at the commit, the walk compares it with now of whoever walks, the
// application on another host maybe, and the later of the two counts. Two clocks kept by NTP stay well within a second
// of each other: five minutes name no skew of two synced hosts as a break, only a clock that stood ahead, and are
// nothing against the days of a retention.
const chainAhead = 5 * time.Minute

// aheadOf is the time after which a time of the chain stands ahead: the later of now and the clock of the database, and
// chainAhead.
func aheadOf(now, clock time.Time) time.Time {
	if clock.After(now) {
		now = clock
	}
	return now.Add(chainAhead)
}

// gap names the places from to that are gone.
func gap(from, to int64) string {
	if from == to {
		return fmt.Sprintf("the entry at place %d was deleted", from)
	}
	return fmt.Sprintf("the entries at places %d to %d were deleted", from, to)
}
