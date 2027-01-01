//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"strings"
	"testing"
)

const (
	headStar = `[data-win="0"] [data-act="fav"]`
	// favNames are the favorites nav2 shows, by their names.
	favNames = `[...document.querySelectorAll('[aria-label=Nav2] [data-favorites] [data-act="favopen"]')].map(n => n.textContent.trim()).join(', ')`
)

func (b *browser) wantFavorites(what, names string) {
	b.t.Helper()
	if !b.waitFor(favNames + ` === ` + strconv.Quote(names)) {
		b.t.Fatalf("%s: nav2 shows %q, want %q", what, b.eval(favNames), names)
	}
	// And the server agrees. Asked anew each time: nav2 shows the mark before the request that keeps it is answered, and
	// one question asked at once could overtake it.
	if !b.waitFor(`(fetch('/api/favorites').then(r => r.json()).then(a => { window.kept = a.map(f => f.title).join(', '); }), window.kept === ` + strconv.Quote(names) + `)`) {
		b.t.Fatalf("%s: the server keeps %q, want %q", what, b.eval(`window.kept`), names)
	}
}

// TestFavorites: the star in the head and in the menus, nav2, the view Favorites, by mouse and by keyboard, and the
// account keeps them (T-219).
func TestFavorites(t *testing.T) {
	s := newTabSet(t, "G", "A")
	b := s.browser
	s.lay("*0:G")
	if got := b.eval(favNames); got != "" {
		t.Fatalf("favorites from the start: %q", got)
	}
	b.clickOn(headStar, 1)
	b.wantFavorites("the star in the head", "G")
	if !b.waitFor(`document.querySelector('` + headStar + `').getAttribute('aria-pressed') === 'true'`) {
		t.Error("the star is not pressed")
	}
	b.rightClickOn(rowNamed(b, "A"))
	b.clickOn(`.context-menu [data-act="fav"]`, 1)
	b.wantFavorites("the menu of a row", "G, A")

	b.open(s.base + "/o/" + s.ids["G"])
	b.ready("G")
	b.wantFavorites("after a reload", "G, A")

	// By the keyboard: the star takes it off again.
	b.eval(`document.querySelector('` + headStar + `').focus()`)
	b.enter()
	b.wantFavorites("the star by keyboard", "A")

	b.rightClickOn(`[aria-label=Nav2] [data-favorites] [data-act="favopen"]`)
	b.clickOn(`.context-menu [data-act="favdel"]`, 1)
	b.wantFavorites("the menu of a favorite", "")

	b.clickOn(headStar, 1)
	b.rightClickOn(rowNamed(b, "A"))
	b.clickOn(`.context-menu [data-act="fav"]`, 1)
	b.wantFavorites("both again", "G, A")

	// The view of nav1 lists them all; its entries open, and the star beside them takes them off.
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="favorites"]`, 1)
	list := `[...document.querySelectorAll('[aria-label=Nav3] [data-act="favopen"]')].map(n => n.textContent.trim()).join(', ')`
	if !b.waitFor(list + ` === 'G, A'`) {
		t.Fatalf("the view lists %q", b.eval(list))
	}
	b.clickOn(`[aria-label=Nav3] [data-act="favopen"][data-id="`+s.ids["A"]+`"]`, 1)
	b.ready("A")
	b.clickOn(`[aria-label=Nav3] [data-act="favdel"][data-id="`+s.ids["A"]+`"]`, 1)
	if !b.waitFor(list + ` === 'G'`) {
		t.Fatalf("the view after taking off: %q", b.eval(list))
	}
	b.clickOn(`[aria-label=Nav3] [data-act="favdel"][data-id="`+s.ids["G"]+`"]`, 1)
	if !b.waitFor(`/No favorites yet/.test(document.querySelector('[aria-label=Nav3]').textContent)`) {
		t.Errorf("the empty view says %q", b.eval(`document.querySelector('[aria-label=Nav3]').textContent`))
	}

	// In the trash, a favorite is not shown.
	b.eval(`window.done = null; (async () => { await fetch('/api/favorites/` + s.ids["A"] + `', {method: 'PUT'}); await fetch('/api/objects/` + s.ids["A"] + `', {method: 'DELETE'}); window.done = true; })(); 1`)
	if !b.waitFor(`window.done === true`) {
		t.Fatal("not deleted")
	}
	b.open(s.base + "/o/" + s.ids["G"])
	b.ready("G")
	b.wantFavorites("in the trash", "")
}

// TestFavoriteFiles: a file takes a star from its menu and from its head, and opens from nav2 (T-219).
func TestFavoriteFiles(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.up = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const roots = (await (await fetch('/api/files')).json()).roots, mine = roots.find(r => r.role === 'user');
		const u = await (await fetch('/api/uploads', {method: 'POST', headers: json, body: JSON.stringify({parent: mine.id, name: 'note.txt', size: 5})})).json();
		await fetch('/api/uploads/' + u.id, {method: 'PATCH', headers: {'Upload-Offset': '0'}, body: 'hello'});
		window.up = (await (await fetch('/api/uploads/' + u.id + '/finish', {method: 'POST'})).json()).id;
	})(); 1`)
	if !b.waitFor(`!!window.up`) {
		t.Fatal("the file was not uploaded")
	}
	id := b.eval(`window.up`)
	b.openMyFiles()
	row := `[aria-label=Nav3] [data-frow="` + id + `"]`
	b.exists(row)
	b.filesSettled()
	b.rightClickOn(row)
	b.clickOn(`.context-menu [data-act="favfile"]`, 1)
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="workspace"]`, 1)
	b.wantFavorites("the menu of a file", "note.txt")
	b.clickOn(`[aria-label=Nav2] [data-favorites] [data-act="favopen"]`, 1)
	b.ready("note.txt")
	if !b.waitFor(`document.querySelector('` + headStar + `')?.getAttribute('aria-pressed') === 'true'`) {
		t.Fatal("the star of the file is not pressed")
	}
	b.clickOn(headStar, 1)
	b.wantFavorites("the star of the file", "")
}

// TestFavoritesOfTheMockup: /dev/ui keeps the star for the visit, with no request to the server.
func TestFavoritesOfTheMockup(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/dev/ui")
	b.ready("")
	b.clickOn(headStar, 1)
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav2] [data-favorites] [data-act="favopen"]')`) {
		t.Fatal("no favorite in the mockup")
	}
	if got := b.eval(`performance.getEntriesByType('resource').map(e => e.name).filter(n => n.includes('/api/favorites')).join()`); strings.TrimSpace(got) != "" {
		t.Errorf("the mockup asks the server: %s", got)
	}
}
