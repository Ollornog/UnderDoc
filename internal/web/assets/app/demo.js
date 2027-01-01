// SPDX-License-Identifier: MIT
// The workspace exactly as in the approved mockup (ADR-16), with real data where UnderDoc has a backend. Sprint 2026-11-08.

const I = {
  page:'<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 16h6"/>',
  folder:'<path d="M3 7h6l2 2h10v10H3z"/>',
  table:'<rect x="3" y="5" width="18" height="14" rx="1"/><path d="M3 10h18M3 15h18M9 5v14M15 5v14"/>',
  excel:'<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 11l6 6M15 11l-6 6"/>',
  images:'<rect x="3" y="5" width="18" height="14" rx="1"/><circle cx="8.5" cy="10" r="1.5"/><path d="m21 16-5-5-8 8"/>',
  view:'<path d="M4 5h16l-6 7v6l-4 2v-8z"/>',
  db:'<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  chev:'<path d="m9 6 6 6-6 6"/>', panel:'<rect x="3" y="5" width="18" height="14" rx="1"/><path d="M9 5v14"/>',
  list:'<path d="M9 7h11M9 12h11M9 17h11M4 7h1M4 12h1M4 17h1"/>', info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  box:'<path d="M3 7h18v13H3zM3 7l3-3h12l3 3"/><path d="M12 11v5"/>', hd:'<rect x="3" y="6" width="18" height="12" rx="1"/><path d="M7 14h.01M11 14h6"/>'
};
/* The workspace is made of C22's building blocks (T-12): its icons are inline SVG marked with data-icon-lu and take their
   size from the block they sit in (a button, a menu entry, the figure of an entry). */
const LU={page:'file-text',folder:'folder',table:'table',chev:'chevron-right',plus:'plus',x:'x',list:'list',search:'search',code:'code',
  split:'columns-2',chat:'message-square',gear:'settings',more:'ellipsis',lock:'lock',pencil:'pencil',book:'book-open',down:'chevron-down',
  up:'chevron-up',win:'app-window',panel:'panel-left',hd:'hard-drive',db:'database',shield:'shield-check',globe:'globe',mail:'mail',
  user:'user',ai:'sparkles',quote:'quote',grid:'layout-grid',check:'square-check',cal:'calendar',clock:'clock',sun:'sun',note:'sticky-note',
  pin:'pin',star:'star',flag:'flag',pulse:'activity',box:'archive',view:'filter',images:'images',video:'video',slides:'presentation',
  grip:'grip-vertical',link:'link',trash:'trash-2',send:'send',alleft:'text-align-start',alcenter:'text-align-center',alright:'text-align-end',
  text:'type',heading:'heading',olist:'list-ordered',hr:'minus',opennew:'external-link',excel:'file-spreadsheet',info:'info',bold:'bold',
  italic:'italic',strike:'strikethrough',back:'chevron-left',layout:'layout-panel-left',board:'kanban',net:'network',spark:'sparkle',eye:'eye',
  gap:'chevrons-up-down',copy:'copy',sort:'arrow-down-a-z',rowup:'between-horizontal-start',rowdown:'between-horizontal-end',
  colleft:'between-vertical-start',colright:'between-vertical-end',rowdel:'table-rows-split',coldel:'table-columns-split'};
const icon = n => `<svg data-icon-lu="${LU[n]||n}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${I[n]||I.page}</svg>`;
/* An icon outside a block that sizes it (in running text, a label, a badge) takes C22's size utility. */
const ic = n => icon(n).replace('<svg ','<svg class="size-4" ');
/* Small parts of the panels and drawers, from C22: a quiet hint, a quiet line in a menu, a button of a panel. */
const hint=(t,attrs='')=>`<p class="text-muted-foreground text-xs"${attrs}>${t}</p>`;
const pbtn=(attrs,label,ico)=>`<button type="button" class="btn" data-variant="outline" data-size="xs" ${attrs}>${ico?icon(ico):''}${label}</button>`;
/* Settings as segments (C22's .button-group of small outline buttons, the chosen one pressed); a group that may not be
   changed is disabled as a whole. */
const segs=(act,opts,cur,extra='',label='')=>{const off=/\bdisabled\b/.test(extra);
  return `<div class="button-group" role="group"${label?` aria-label="${label}"`:''}${off?' aria-disabled="true"':''}>${opts.map(x=>{const [id,l]=Array.isArray(x)?x:[x,x];return `<button type="button" class="btn" data-variant="outline" data-size="xs" data-act="${act}" data-id="${id}" aria-pressed="${String(cur)===String(id)}" ${extra}>${l}</button>`;}).join('')}</div>`;};
/* A row of a panel: its name, then its control at the end. */
const prow=(name,ctrl,attrs='')=>`<div class="flex flex-wrap items-center justify-between gap-3"${attrs}><span class="text-sm">${name}</span>${ctrl}</div>`;
/* A panel of nav3 (profile, settings, administration, a source): C22's card with a heading. */
const panel=(inner,attrs='')=>`<aside class="card gap-3 px-4 py-4"${attrs}>${inner}</aside>`;
const ptitle=t=>`<h3 class="font-semibold">${t}</h3>`;
/* A hint in a page or a list: C22's alert. */
const note=(t,attrs='')=>`<div class="alert"${attrs}><section>${t}</section></div>`;
/* A table of made-up content: C22's .table in its container. */
const tableHtml=(h,rows)=>`<div class="table-container"><table class="table"><thead><tr>${h.map(x=>`<th>${x}</th>`).join('')}</tr></thead><tbody>${rows.map(r=>`<tr${r.dim?' data-style="opacity:.55"':''}>${r.map(x=>`<td>${x}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`;
/* A to-do in a window: C22's framed entry with its checkbox; done is checked (C22 strikes it through), the due date at
   its end. The checkbox carries the app's action, read on change. */
const todoItem=(x,k,act,extra='')=>`<label class="item" data-variant="outline" data-size="sm" role="listitem"><input class="input" type="checkbox" data-act="${act}" data-id="${k}"${extra} aria-label="${TX.coll.done(esc(x.t))}"${x.done?' checked':''}><section><h4>${esc(x.t)}</h4></section>${x.due?`<aside><time>${x.due}</time></aside>`:''}</label>`;
/* The types of objects; the kinds of modules join them from the register (modules.js, ADR-38), and a kind nobody
   registered shows with a neutral icon and its name, never as an error. */
/* The words of the workspace shell (T-32, T-179): English here, German in i18n/de.js under the same names. */
const TX=UDI18n.table('shell', {
  res: {
    values: 'Values',
    snippets: 'Snippets',
    dbs: 'Databases and views',
    ext: 'External sources',
    valueHead: ['Name', 'Value', 'Source', 'Used in'],
    snippetHead: ['Name', 'Kind', 'Used in'],
    dbHead: ['Name', 'Type', 'Placed in workspace', 'Used in', 'Tags'],
    extHead: ['Name', 'Kind', 'Data age', 'State'],
  },
  types: {
    folder: 'Folder', page: 'Page', table: 'Table', excel: 'Excel file', images: 'Image collection', view: 'Database view', db: 'Database',
    coll: 'Collection', line: 'Line', space: 'Space', dir: 'Folder on disk', res: 'Resource', mail: 'Mail', todo: 'To-do list',
    kanban: 'Kanban board', video: 'Video', slides: 'PowerPoint', notes: 'Quick notes', ipnet: 'IP range', devices: 'Device list',
    cal: 'Calendar', time: 'Time', vacation: 'Vacation', bookmark: 'Bookmark', news: 'News entry', file: 'File', fdir: 'Folder', epd: 'Time tracking', trash: 'Trash', problems: 'Problems',
  },
  acc: { edit: 'Can edit', comment: 'Can comment', read: 'Read only', none: 'Nobody else' },
  coll: {
    line: (where) => `Line ${where}`,
    space: (where) => `Space ${where}`,
    atTop: 'at the top of it',
    below: 'below it',
    entries: (n) => `${n} entries`,
    entriesLabel: 'Entries',
    owner: 'Owner',
    others: 'Others can',
    asDefault: ' (the default)',
    visibleTo: 'Visible to',
    onlyYou: 'only you',
    everyone: 'everyone signed in',
    settings: 'Settings',
    name: 'Name',
    nameLabel: 'Name of the collection',
    nobody: 'Nobody',
    asAbove: 'As above',
    edit: 'Edit',
    comment: 'Comment',
    read: 'Read',
    onlyOwner: 'Only the owner sets this',
    inherited: 'Everyone in this workspace. Inherited by everything in it, unless something sets its own. The owner can always edit, and only the owner sets this; groups and people get roles in its rights.',
    rights: 'Rights and sharing',
    empty: 'Empty. New + at its heading in nav3 adds something.',
    folderReadOnly: 'The folder source is read only',
    notHere: 'Not here',
    done: (title) => `Done: ${title}`,
  },
  tree: {
    workspace: 'Workspace',
    readOnlySource: 'The folder source is read only. Pages are made in collections of the database',
    demoContent: 'Demo content. Pages are made in collections of the database',
    noEdit: (may) => `You may only ${may} this page`,
    commentOn: 'comment on',
    read: 'read',
    fromSource: 'From the folder source, read only: change the file in the share, or import the folder (underdoc import)',
    madeUp: 'Made-up content of the demo, not editable',
    tagged: (tag) => `All objects tagged ${tag}`,
    toggle: (name) => `Toggle ${name}`,
    inside: (n) => `${n} inside`,
    stayClosed: (limit) => `; more than ${limit} stay closed until you open them`,
    decoRemove: (name) => `${name}: drag it, or right click to remove it`,
    name: 'Name',
    open: 'open',
    noneOpen: 'No collection is open. Pick one in nav2.',
    openColl: (name) => `Open ${name}`,
    newIn: (name) => `New in ${name}`,
    autoHint: (limit) => `Lists open by themselves up to ${limit} children (Settings). A number tells how many wait inside.`,
    newLabel: 'New',
    comesLater: 'Comes later',
    demoBadge: 'Demo',
  },
  /* The headings of the automatic sections, by the key the server names them with; a table of fields is headed by its
     folder, and by `fields` where the reader may not know it. */
  auto: {
    note: '(automatic)',
    records: 'Records that link here',
    links: 'Links here',
    usedIn: 'Embedded in',
    embeds: 'Embedded content',
    notLinked: 'More pages in this folder',
    tags: 'Pages per tag',
    netplan: 'Network plan',
    fields: 'Pages with fields',
  },
  add: {
    groups: { tables: 'Tables', databases: 'Databases', records: 'Records', boards: 'Boards and lists', media: 'Media', organize: 'Organize' },
    make: 'Make',
    setApart: 'Set apart',
    bringIn: 'Bring in',
    collection: 'Collection',
    line: 'Line',
    space: 'Space',
    import: 'Import',
    link: 'Link',
    fromTemplate: 'From a template',
    modules: 'Modules',
    importBookmarks: 'Import bookmarks',
    newInNav2: 'New in nav2',
    newInColl: (name) => `New in ${name}`,
    typeToFilter: 'Type to filter',
    filter: 'Filter',
    nothing: 'Nothing matches.',
  },
  item: {
    removeFromNav2: 'Remove from nav2',
    showInNav2: 'Show in nav2',
    turnInto: (to) => `Turn into a ${to}`,
    folder: 'folder',
    collection: 'collection',
    sourceReadOnly: 'The folder source is read only',
    privateStays: 'Private notes stay',
    onlyOwner: 'Only its owner deletes a collection at the top',
    embeddedIn: (places) => `Embedded in ${places}. You choose what happens there.`,
    hiddenPages: (n) => `${n} ${n === 1 ? 'page' : 'pages'} you cannot see`,
    deleteYes: 'Delete? Yes',
    del: 'Delete',
    exportFiles: 'Export as files',
    exportMarkdown: 'Export as Markdown',
    importTable: 'Import a table…',
    importZip: 'Import Markdown or HTML…',
    pdf: 'Save as PDF',
    folderPdf: 'Save with its pages as PDF',
    copyTo: 'Copy to…',
    copyOf: (name) => `Copy “${name}” to`,
    searchPlace: 'Search places …',
    noTarget: 'No place to copy to.',
    duplicate: 'Duplicate',
    sortAZ: 'Sort its children A to Z',
    sortZA: 'Sort its children Z to A',
  },
  ctx: {
    copen: 'Open, close what is not kept open',
    keepStop: 'Stop keeping it open',
    keep: 'Keep it open',
    alsoDouble: 'Also a double click',
    close: 'Close',
    overview: 'Open its overview',
    newInIt: 'New in it',
    newColl: 'New collection inside it',
    lineBelow: 'Line below it',
    spaceBelow: 'Space below it',
    settingsName: 'Settings and name',
    remove: 'Remove',
    window: 'Window',
    ai: 'AI assistant',
    selected: (n) => `${n} selected`,
    openTabs: 'Open as tabs',
    openNav3: 'Open them in nav3',
    keepThem: 'Keep them open',
    clearSel: 'Clear the selection',
    open: 'Open',
    ownTab: 'Open as a tab of its own',
    newColumn: 'Open in a new column',
    newBelow: 'New page below it',
    copyLink: 'Copy link',
    settingsMeta: 'Settings and metadata',
    moveUp: 'Move up',
    moveDown: 'Move down',
    rename: 'Rename',
    withEditing: 'Comes with editing',
    newLabel: 'New',
    hideNav: 'Hide nav2 and nav3',
  },
  nav: {
    notBuilt: ', not in the first build',
    decoRemove: (name) => `${name}: drag it, or right click to remove it`,
    collName: 'Name of the collection',
    liesIn: (place) => `Lies in ${place}, shown here too`,
    collections: 'Collections',
    newInNav2: 'New in nav2',
    newThing: 'New: a collection, a line, a space',
    exact: 'Exact words',
    full: 'Full text',
    meaning: 'Similar meaning',
    askAI: 'Also ask AI',
    admin: 'Administration',
    newColl: 'New collection',
    addSource: 'Add a source',
    myFiles: 'My files',
    share: 'Share',
    newList: 'New list',
    allCals: 'All calendars',
    importCal: 'Import a calendar',
    timeTracking: 'Time tracking',
    thisWeek: 'This week',
    lastWeek: 'Last week',
    october: 'October',
    export: 'Export',
    leave: 'Leave planning',
    planVacation: 'Plan a vacation',
    newBoard: 'New board',
    inbox: 'Inbox',
    sent: 'Sent',
    archive: 'Archive',
    import: 'Import',
    subscribe: 'Subscribe',
  },
  search: {
    recent: 'Recent',
    tags: 'Tags',
    mockAnswerTitle: 'AI answer, made up for this mockup',
    mockAnswer: (sources) => `A real answer would stand here in one or two sentences. Sources: ${sources}.`,
    mockMeaning: 'In this mockup, this finds the same hits as full text.',
    hits: (n) => `${n} ${n === 1 ? 'hit' : 'hits'}`,
    nothing: 'Nothing found. Another strategy may help.',
    filter: (n) => (n ? `Filter (${n})` : 'Filter'),
    type: 'Type',
    allTypes: 'All types',
  },
  status: {
    words: (n) => `${n} words`,
    characters: (n) => `${n} characters`,
    lines: (n) => `${n} lines`,
    minRead: (n) => `${n} min read`,
    rows: (n) => `${n} rows`,
    columns: (n) => `${n} columns`,
    images: '6 images',
    children: (n) => `${n} children`,
    label: 'Status of the document',
  },
  embedKinds: { part: 'Part', section: 'Section', block: 'Block', page: 'Page' },
  facts: {
    external: 'External',
    internal: 'Internal',
    data: 'Data',
    value: 'Value',
    database: 'Database',
    metadata: 'Metadata',
    name: 'Name',
    type: 'Type',
    description: 'Description',
    inWorkspace: 'In workspace',
    onDisk: 'On disk',
    created: 'Created',
    changed: 'Changed',
    by: (when, who) => `${when} by ${who}`,
    owner: 'Owner',
    visibleTo: 'Visible to',
    onShare: 'On the share',
    openSamba: (who) => `Open over Samba by ${who}`,
    uses: 'Uses',
    nothingYet: 'Nothing yet.',
    usedIn: 'Used in',
    noOther: 'No other document.',
    versions: 'Versions',
    closeDrawer: (label) => `Close ${label.toLowerCase()}`,
  },
  cmt: {
    none: 'No comments on this yet.',
    write: 'Write a comment',
    writeHint: 'Write a comment, then Enter',
    belongs: 'A comment belongs to an element of the page. Point at a paragraph, heading, list or table and click its speech bubble.',
    title: 'Comments',
    elsewhere: 'Elsewhere on this page',
    onPage: 'On this page',
  },
  gear: {
    trying: (tried, stored) => `Trying ${tried}, stored: ${stored}`,
    onlyChange: 'Only who may change this sets it',
    onlyOwner: 'Only the owner sets this',
    title: 'Document settings',
    view: 'View',
    contents: 'Contents',
    tocs: { marker: 'marker', side: 'side', hidden: 'hidden' },
    width: 'Width',
    widths: { slim: 'slim', wide: 'wide', full: 'full' },
    pageView: 'Page view',
    comesLater: 'Comes later',
    dinLater: 'DIN A4, later',
    template: 'Template',
    templates: { off: 'off', offered: 'offered' },
    others: 'Others can',
    setHere: 'Set here',
    inherited: (may) => `Inherited: ${may}`,
    accs: { inherit: 'inherit', edit: 'edit', comment: 'comment', read: 'read' },
    keptDb: 'Both are kept with this document, for everyone who opens it.',
    keptDemo: 'Both belong to this document, in its metadata. The source view shows them. Here a change lasts until you reload.',
    peopleLinks: 'People, groups and links',
    rights: 'Rights and sharing',
    passwordsIn: 'Passwords in the text',
    passwords: 'Passwords',
  },
  tags: {
    remove: (tag) => `Remove the tag ${tag}`,
    add: 'Add a tag',
    addHint: 'Add a tag, then Enter',
    onlyChange: 'Only who may change this adds tags.',
    fromFile: 'Tags of the folder source come from the front matter of the file.',
    title: 'Tags',
    none: 'No tags yet.',
    badTag: 'A tag is 1 to 40 letters, digits, - _ or ., and an object has at most 50.',
    saveFailed: 'The tags could not be saved.',
  },
  desc: {
    title: 'Description',
    hint: 'What this is for, then Enter',
    oneLine: 'A description is one line of at most 120 characters.',
    kept: 'Description kept.',
    removed: 'Description taken away.',
    onlyChange: 'Only who may change this sets its description.',
    failed: 'The description could not be saved.',
    viewOnly: 'Only who may change this sets it.',
    viewFailed: 'The view could not be saved.',
    templateOnly: 'Only who may change this page offers it.',
    templateFailed: 'The template could not be saved.',
  },
  tab: {
    general: 'General tab: the next document replaces it. Drag it to keep it as a tab.',
    openedBefore: 'Opened here before',
    openedBeforeHint: 'Opened here before, up to 15',
    close: 'Close',
    closeDoc: (name) => `Close ${name}`,
  },
  win: {
    openIn: (n) => `Open in window ${n}`,
    allTabs: 'All tabs of this window',
    closeWindow: 'Close window',
    ai: 'AI assistant',
    tab: 'Tab',
    openedBefore: 'Opened here before',
    nothingYet: 'Nothing yet.',
    tabsOf: 'Tabs of this window',
    emptyGeneral: 'empty general tab',
    window: (n) => `Window ${n}`,
    emptyTitle: 'Empty.',
    emptyHint: 'What a list opens lands here, in the active window.',
    inDoc: 'In this document',
    sections: (n) => `${n} sections`,
    contents: 'Contents',
    find: 'Find on this page',
    prevHit: 'Previous hit',
    nextHit: 'Next hit',
    path: 'Path',
    othersMay: 'What others may do here',
    editing: 'Editing',
    reading: 'Reading',
    editingHint: 'Editing. Click to read',
    readingHint: 'Reading. Click to edit',
    readOnly: 'Read only',
    readOnlyWhy: (why) => `Read only. ${why}`,
    tools: 'Tools',
    source: 'Source view',
    alsoColumn: 'Show also in a new column',
    comments: 'Comments',
    commentsN: (n) => `Comments, ${n}`,
    noComments: 'No comments here: this page comes from the folder source, read only. Comments are kept on pages of the database.',
    settings: 'Document settings',
    more: 'More',
    windowTabs: 'Window and tabs',
    windowTabsHint: 'Window and tabs: keep as a tab, a new column, opened before',
  },
  tabMenu: {
    clear: 'Clear',
    close: 'Close',
    middle: 'Also a middle click',
    others: 'Close others',
    right: 'Close to the right',
    left: 'Close to the left',
    all: 'Close all',
    keep: 'Keep as a tab of its own',
    duplicate: 'Duplicate',
    copyPath: 'Copy path',
    newLeft: 'Move to new column, left',
    newRight: 'Move to new column, right',
    moveLeft: 'Move to the window on the left',
    moveRight: 'Move to the window on the right',
    closeWindow: 'Close window',
  },
  quick: {
    into: 'Into',
    where: 'Where it goes',
    notes: 'Quick notes',
    typeNote: 'Just type, Enter keeps it as a note',
    typePage: 'Just type, Enter makes a page',
    newLabel: 'New',
    card: 'A card in Quick notes. It can move to a collection later.',
    page: (coll) => `A Markdown page at the top of ${coll}. Drag it to its place.`,
    template: 'From a template',
    pick: 'Pick a collection for other types.',
    startAs: 'Or start as',
    later: 'Comes later',
    pageMd: 'Page, Markdown',
    newThing: (type) => `New ${type.toLowerCase()}`,
    notSaved: 'not saved, this is a mockup',
    you: 'you',
    now: 'now',
    asColl: 'As its collection',
    stat: 'new',
    empty: 'Empty. Drag it in the list to where it belongs.',
  },
  mockFiles: {
    notPlaced: '△ not placed',
    myFiles: 'My files',
    share: 'Share',
    ownFolder: 'your own folder',
    theShare: 'the share',
    files: 'Files',
    onlyYou: 'Only you',
    follows: 'Follows the disk or share',
    entries: (n) => `${n} entries`,
    note: 'Moving something here does not move it in your workspace, and the reverse holds too. Lock files stay hidden in normal use. Upload and share access come with M-2.',
    head: ['Name', 'Size', 'Changed', 'In your workspace', 'Tags'],
    unplaced: 'This file lies on the disk but has no place in your workspace yet.',
    unplacedHint: 'Not placed in the workspace',
  },
  mockMail: {
    path: 'not a file, from the mail account',
    one: '1 message',
    mail: 'Mail',
    from: 'From',
    to: 'To',
    you: 'you',
    date: 'Date',
    reply: 'Reply, and linking a mail to a document, are to be settled in M-22.',
  },
  resource: {
    noFolder: (m) => `What has no place in a folder. Comes with ${m}.`,
    notFile: 'not a file',
    resources: 'Resources',
    mayRead: 'What you may read',
    everyone: 'Everyone with access to this workspace',
    entries: (n) => `${n} entries`,
    fieldHead: ['Field', 'Content'],
    livesIn: 'Lives in',
    kinds: {part: 'Part', section: 'Section', block: 'Block'},
    places: (n) => n === 1 ? '1 place' : `${n} places`,
    unused: 'not used yet',
    valueHead: ['Name', 'Value', 'Page', 'Used in'],
    valueNote: 'Parts with a name. Mark text in a page and name it to make one.',
    snippetHead: ['Text', 'Kind', 'Page', 'Used in'],
    snippetNote: 'Parts, sections and blocks that other pages embed.',
  },
  mods: {
    mail: ['Mail', 'An entry in nav1'],
    private: ['Private area', 'Entries at the bottom of nav1'],
    bookmarks: ['Bookmarks', 'A document type, with an import'],
    news: ['News', 'An entry in nav1'],
    ai: ['AI assistant', 'A drawer on the right'],
    network: ['Network', 'IP ranges and device lists, as document types'],
    lists: ['To-do and Kanban', 'Two document types'],
    video: ['Video', 'A document type'],
    slides: ['PowerPoint', 'A document type'],
    notes: ['Quick notes', 'A document type'],
  },
  look: {
    stages: ['Icon', 'Stacked', 'Text', 'Beside'],
    on: 'On',
    off: 'Off',
    appearance: 'Appearance',
    theme: 'Theme',
    themes: {system: 'System', light: 'Light', dark: 'Dark'},
    scale: 'Page scale',
    smaller: 'Smaller',
    backTo: 'Back to 100%',
    larger: 'Larger',
    navigation: 'Navigation',
    clicks: 'Clicks',
    clicksHint: 'A click opens only this. Ctrl and click selects it too, Shift and click a range: dragging one moves them all, and on a window they open as tabs. A double click keeps a collection open, or no longer; a middle click opens a document as a tab of its own. A click on a collection closes the others unless they are kept open. Anything with children also opens them in nav3, and a second click closes them.',
    lists: 'Lists',
    openUpTo: 'Open by themselves up to',
    children: 'children',
    width: 'Width, or drag the right edge of each column',
    backDefault: 'Back to the default',
    reset: (px) => `${px} px, reset`,
    documents: 'Documents',
    openFor: 'Open documents for',
    reading: 'Reading',
    editing: 'Editing',
    openHint: 'The button left of the title turns a document between reading and editing; this says how it opens. Only pages you may change open for editing.',
    notifications: 'Notifications',
    notifHint: 'Mail for mentions and replies comes with M-16.',
    keepHint: 'These belong to you. With the database your account keeps them; without, this browser does.',
  },
  admin: {
    users: ['Users and groups', 'Who exists, who is in which group, who may administer. Comes with M-5.'],
    src: ['Sources', 'Connections to outside systems. Switch on the module Sources to set them up.'],
    store: ['Storage and backup', 'Where documents lie, the share, the export. Comes with M-2.'],
    signin: ['Sign-in', 'How people sign in. The gate in front decides today.'],
    audit: ['Audit log', 'Who did what. Comes with M-2 and M-5.'],
    signinHint: 'Everyone signs in through the sign-in gate in front of UnderDoc. Who may come in, the ways in and the accounts are managed there; administrators hold the role of the app there.',
    modules: 'Modules',
    offHint: 'Off means gone for everyone, and no data is touched.',
    offAdminHint: 'Off means gone for everyone, and no data is touched. Only administrators see this part of the profile.',
    switchModules: 'Switch modules',
    hideForMe: 'Hide modules for me',
    trash: 'Alive in the trash',
    ai: 'AI',
  },
  prof: {
    set: {acct: 'Account', look: 'Appearance', navi: 'Navigation', docs: 'Documents', notif: 'Notifications'},
    adm: {mods: 'Modules', users: 'Users and groups', src: 'Sources', store: 'Storage and backup', signin: 'Sign-in', audit: 'Audit log'},
  },
  priv: {
    views: {todo: 'To-do', cal: 'Calendar', time: 'Time', vac: 'Vacation', notes: 'Notes'},
    open: (name) => `Open ${name}`,
    addTodoIn: (name) => `Add a to-do in ${name}`,
    addTodo: 'Add a to-do',
    allCalendars: 'All calendars',
    nov: (d) => `Nov ${d}`,
    thisWeek: 'This week',
    lastWeek: 'Last week',
    october: 'October',
    weekdays: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri'],
    week: (n) => `Week ${n}`,
    days: (n) => `${n} days`,
    mar: 'Mar',
    jul: 'Jul',
    onlyYou: 'Only you can see this.',
    nothingOpen: 'Nothing open. Pick a list in nav2.',
  },
  time: {
    path: 'not a file, private',
    place: 'Private › Time tracking',
    vis: 'Only you, and your organization what you record for it',
    by: 'you',
    stat: 'Time tracking',
    lock: 'Only you see this. What you record for the organization of this workspace its administrators see.',
  },
  samba: {
    share: 'SMB share',
    shownOnce: (name, pass) => `App password for <code>${name}</code>, shown only now: <code>${pass}</code>. Windows asks for it once and keeps it.`,
    domainHint: (name) => `Reach your files as a network drive on Windows with your domain account <code data-samba-domain-name>${name}</code>: no app password, the domain checks your password.`,
    noDomainName: 'Your account has no name a domain account can have here: ask an administrator.',
    useDomain: 'Use my domain account',
    intro: 'Reach your files as a network drive on Windows, with a user name and an app password of their own. The password is shown once, and only its hash is kept.',
    userName: 'User name',
    userAria: 'Samba user name',
    make: 'Make an app password',
    notTaken: 'Not taken from the share',
    stay: 'They stay on the share without a version. Make room, then save again.',
    domainAccount: (name) => `Domain account <code data-samba-user>${name}</code>. In Windows: map a network drive to a path below; a computer of the domain signs in by itself.`,
    noShare: 'No share yet: the next pass of the share gives them.',
    stopAccount: 'Stop SMB for this account',
    account: (name) => `User name <code data-samba-user>${name}</code>. In Windows: map a network drive to a path below, with this name and your app password.`,
    newPass: 'New app password',
    removePass: 'Remove the app password',
    askStop: 'Stop SMB for this account? The share turns it away at once.',
    askRemove: 'Remove the app password? SMB stops at once for this account.',
  },
  account: {
    gate: 'Name, mail and groups come from the sign-in gate, which also keeps the ways in and the sessions. Favorites, settings and the private area belong to this account.',
    agent: 'This request comes from an agent, not from a session: it may not manage rights, share or delete for good.',
    signOut: 'Sign out',
  },
  lists: {
    nothingYet: 'Nothing here yet.',
    mayNot: 'Others may not change this collection.',
    notMade: 'It could not be made.',
    addSource: 'Add a source',
    sources: [['SMB share', 'A Windows or NAS share'], ['WebDAV', 'A cloud folder over WebDAV'], ['SFTP', 'A folder on a server'], ['S3', 'An object store bucket']],
    sourceHint: 'Later. A source you add shows here next to your files and the share, and every user sees only the sources they may use.',
    myFilesYou: 'My files · only you',
    share: 'Share',
    allMine: 'All my files',
    allShare: 'All of the share',
    importLabel: 'Import',
    fromBrowser: 'From a browser',
    importHint: 'Every browser exports its bookmarks as one HTML file.',
    subscribe: 'Subscribe',
    addFeed: 'Add a feed',
    newsHint: 'Later. Made-up entries.',
    allOf: (name) => `All ${name.toLowerCase()}`,
    nothingHere: 'Nothing here.',
    mailHint: 'Comes with M-22. Made-up mail.',
  },
  msg: {
    topOnly: 'Only administrators and whoever holds the role to create spaces make a collection at the top.',
    checked: 'Checked.',
    nameValue: 'Type a name for the value first.',
    headerRow: 'The header row stays: a table needs one.',
    lastColumn: 'The last column stays: a table needs one.',
    notInTable: 'The cursor is not in a table.',
    onClipboard: 'What you wrote is on the clipboard.',
    noClipboard: 'The clipboard could not be written.',
    addressCopied: 'Address copied. Paste it alone into a block to embed this one.',
    mayNotAdd: 'Others may not add here.',
    folderFailed: 'The folder could not be made.',
    ownerSets: 'Only the owner sets what others may do.',
    accessFailed: 'What others may do could not be saved.',
    mayNotChange: 'Others may not change this.',
    turnedFailed: (kind) => `It could not be turned into a ${kind}.`,
    notSavedYet: 'The page is not saved yet. Try again in a moment.',
    mayNotChangeName: (name) => `You may not change ${name}.`,
    blockNotMoved: 'The block could not be moved.',
    movedTo: (name) => `Moved to ${name}. Its old address leads there.`,
    noteNotKept: 'The note could not be kept.',
    mayNotChangePage: 'Others may not change this page.',
    stays: (detail) => `${detail} What you wrote stays in the editor.`,
    saveFailed: 'The page could not be saved. What you wrote stays in the editor.',
    notAligned: 'The block could not be aligned.',
    backEverywhere: 'It is back, everywhere.',
    copyHere: 'The copy is in this page now.',
    didNotWork: 'That did not work.',
    mayNotAddPages: 'Others may not add pages here.',
    pageFailed: 'The page could not be made.',
    commentsFailed: 'The comments could not be loaded.',
    readNotComment: 'Others may only read here, not comment.',
    commentReplied: 'Others have replied to this comment. Resolve it instead.',
    commentLength: 'A comment has 1 to 10000 characters.',
    mayNotChangeColl: 'Others may not change this collection.',
    notAdded: (kind) => `The ${kind} could not be added.`,
    notRemoved: (kind) => `The ${kind} could not be removed.`,
    movedMeanwhile: 'Someone moved it meanwhile: nothing was changed. Reload to see where it lies now.',
    notMovedThere: 'It could not be moved there.',
    notCopied: 'It could not be copied.',
    copiedTo: (name) => `Copied to ${name}.`,
    noState: 'The workspace could not be loaded',
    noStateHint: 'The server did not answer. Check the connection or sign in again.',
    reload: 'Try again',
    nothingDeleted: 'Nothing was deleted.',
    mayNotDelete: 'Others may not delete this.',
    notDeleted: 'It could not be deleted.',
    inTrash: (name) => `${name} is in the trash.`,
    deleted: (name) => `${name} is deleted.`,
    problemsUnread: 'The problems could not be read.',
    trashUnread: 'The trash could not be read.',
    restoreFirst: (name) => `First restore ${name}, where it lay.`,
    cannotGoBack: 'It cannot go back there.',
    restoredReload: 'Restored. Reload to see it where it lay.',
    backPrivate: (name) => `${name} is back, in your private notes: its place is in the trash.`,
    back: (name) => `${name} is back.`,
    mayNotAddThere: 'Others may not add there.',
    notRestored: 'It could not be restored.',
    typeTrash: 'Type Trash to empty it.',
    typeName: 'Type its name exactly to delete it for good.',
    onlyOwnerForever: 'Only its owner or an administrator deletes it for good, in the browser.',
    confirmGate: (code) => `Confirm it in the sign-in gate, code ${code}`,
    trashNotEmptied: 'The trash could not be emptied.',
    movedToFiles: (name) => `Moved to the files as ${name}.`,
    proposed: 'Proposed, not saved: a person accepts it in the browser.',
    restoredVersion: 'Restored as a new version.',
    toTrash: 'Moved to the trash.',
  },
  fav: {
    title: 'Favorites',
    all: 'All favorites',
    add: 'Add to favorites',
    remove: 'Remove from favorites',
    removeNamed: (name) => `Remove ${name} from favorites`,
    empty: 'No favorites yet. The star in the head of a document, or its menu, adds one.',
    failed: 'The favorite could not be saved.',
  },
  viewed: {
    title: 'Recently viewed',
    all: 'Newest first',
    empty: 'Nothing here yet. What you open yourself shows up here, for you alone.',
    off: 'Switched off: nothing is kept. Your profile switches it on.',
    instanceOff: 'This instance keeps no list of what was viewed.',
    keep: 'Keep a list of what I view',
    turnOn: 'Switch on: keep a list of what I view',
    admin: 'Recently viewed on this instance',
    modes: { off: 'Off: nobody has a list.', optin: 'Opt-in: each person switches it on in their profile.', on: 'On: a list is kept unless a person switches it off.' },
    adminHint: 'The operator sets this with UNDERDOC_RECENTS.',
    hint: 'Up to 50 entries with the time you opened them. In UnderDoc only you see them; whoever runs the database or holds its backups can read them. Switching it off empties the list.',
    clear: 'Clear the list',
    failed: 'The list could not be saved.',
  },
  top: {
    favorites: 'Favorites',
    recent: 'Recent',
    searchPlaceholder: 'Search · Ctrl+K',
    search: 'Search',
    searchHint: 'Search: / here, Ctrl+K anywhere',
    newLabel: 'New',
    newHint: 'New: type a note or pick a type',
    private: 'Private',
    onlyYouSee: 'Only you see this',
    workspace: 'Workspace',
    files: 'Files',
    resources: 'Resources',
    rights: 'Rights',
    news: 'News',
    mail: 'Mail',
    profile: 'Profile',
    profileHint: 'Profile, settings and administration',
    width1: 'Width of nav1',
    width2: 'Width of nav2',
    width3: 'Width of nav3',
    snaps: 'Drag: snaps to the next view',
    drag: 'Drag to change the width',
  },
  page: {
    table: (head) => `Table: ${head}`,
    commentsOn: (n) => `${n} comments on this`,
    comment: 'Comment on this',
    copyTable: 'Copy the address of this table',
    noHit: 'no hit',
  },
  ai: {
    aboutDoc: (name) => `Made up for this mockup. A real answer about “${name}” would stand here, with links to its sources.`,
    openFirst: 'Made up for this mockup. Open a document, and the answer can refer to it.',
    nothingOpen: 'nothing open',
    assistant: 'AI assistant',
    about: 'About:',
    conversation: 'Conversation',
    ask: 'Ask about the open document, or let it draft something.',
    prompts: ['Summarize this', 'Find related documents', 'Draft a note from this'],
    field: 'Ask, then Enter',
    fieldAria: 'Ask the AI',
    settled: 'Which model, and where it runs, is settled in M-13. It is off until an administrator sets it up.',
  },
  make: {
    newList: 'New list',
    newBoard: 'New board',
    newTodo: 'New to-do',
    newPage: 'New page',
    newFolder: 'New folder',
    newCollection: 'New collection',
    asParent: 'As its parent',
    empty: 'Empty.',
    line: 'Line at the end',
    space: 'Space at the end',
    problems: 'Problems',
    trash: 'Trash',
    newIn: (name) => `New in ${name}`,
    newColumn: 'New column',
    moveHere: 'Move here',
    openHere: 'Open here',
    linkCopied: (name) => `Link copied: ${name}`,
    tableLink: (addr) => `Link copied: /o/${addr}. Pasted into another page, the table shows there and stays in one place.`,
    pathCopied: (path) => `Path copied: ${path}`,
  },
  arch: {
    show: 'Show the archive',
    hide: 'Hide the archive',
    none: 'Nothing archived that you may read.',
    readOnly: 'Archived, read only',
    archived: 'Archived',
    note: 'Read only until its owner or an administrator restores it.',
    archive: 'Archive this space',
    restore: 'Restore from the archive',
    ask: (n) => `Archive ${n}? It stays with everything in it, without a limit, hidden from the tree and the search, and read only for everyone until it is restored. Share links lend nothing meanwhile.`,
    done: 'Archived. Show the archive to find it again.',
    back: 'Restored from the archive.',
    refused: 'Only its owner or an administrator archives or restores a space, in the browser.',
    failed: 'The archive could not be changed.',
    search: 'Also in the archive',
    notCollection: 'The collection could not be made.',
    notRenamed: 'The new name could not be saved.',
  },
  ed: {
    kinds: {p: 'Text', h1: 'Heading 1', h2: 'Heading 2', h3: 'Heading 3', ul: 'Bulleted list', ol: 'Numbered list', todo: 'To-do list', quote: 'Quote', code: 'Code'},
    divider: 'Divider',
    table: 'Table',
    embed: 'Embed a block or page',
    embedHint: 'Paste the address from Copy address',
    password: 'Password',
    passwordHint: 'Kept sealed on the server; the text holds only a reference (ADR-7)',
    image: 'Image',
    file: 'File',
    filesLater: 'Comes with the store for files',
    tables: {rowAbove: 'Row above', rowBelow: 'Row below', colLeft: 'Column left', colRight: 'Column right', rowDelete: 'Delete row', colDelete: 'Delete column', alignLeft: 'Align column left', alignCenter: 'Center column', alignRight: 'Align column right'},
    formats: {bold: 'Bold (Ctrl+B)', italic: 'Italic (Ctrl+I)', strike: 'Strikethrough', code: 'Inline code', link: 'Link (Ctrl+K)'},
    moveUp: 'Move up',
    moveDown: 'Move down',
    remove: 'Delete',
    editBlock: 'Edit this block',
    block: (id) => `Block ${id}`,
    copyAddress: 'Copy address',
    onlyRead: 'Only read here',
    comment: 'Comment',
    alignBlock: 'Align the block',
    alignLeft: 'Align left',
    center: 'Center',
    alignRight: 'Align right',
    usedIn: (list) => `Used in ${list}`,
    unused: 'Not used elsewhere',
    handle: (id, editing) => `Block #${id}: address, ${editing ? 'moving' : 'editing'}, comments`,
    moveToPage: 'Move to page',
    moveBlockTo: (id) => `Move #${id} to`,
    pageToMove: 'Page to move the block to',
    searchPage: 'Search pages …',
    noPage: 'No page found.',
    backToMenu: 'Back to the menu',
    empty: 'Empty.',
    clickToWrite: 'Click Reading to write.',
    takeNote: 'Take a note, then Enter',
    takeNoteAria: 'Take a note',
    noNotes: 'No notes yet.',
    changedElsewhere: 'This page was changed elsewhere meanwhile, so it was loaded again; what you wrote since it was last saved is not in it.',
    copyMine: 'Copy what I wrote',
    close: 'Close',
    write: 'Write',
    turnInto: 'Turn into',
    format: 'Format',
    secretTitle: 'Password: kept sealed, the text holds a reference',
    markedText: 'Marked text',
    copyTitle: 'Copy as text, with no tie',
    copyAria: 'Copy as text',
    embedTitle: 'Embed elsewhere: copies the address of the marked text',
    embedAria: 'Embed elsewhere',
    valuePlaceholder: 'Name it as a value',
    valueName: 'Name of the value',
    valueTitle: 'Make the marked text a value with this name, and copy its address',
    valueAria: 'Make a value',
    markdown: (name) => `Page ${name}, Markdown`,
    page: (sid) => `Page ${sid}`,
    loading: 'Loading…',
    loadFailed: 'This page could not be loaded.',
    editorFailed: 'The editor did not load. Reload the page to try again.',
    editorLoading: 'Loading the editor…',
    otherWindow: 'This page is being written in another window.',
    versionsForEditors: 'Versions are for whoever may edit this page.',
    noChanges: 'No changes yet.',
    ai: '(AI)',
    deleted: 'deleted',
    emptyVersion: '(empty)',
    copiedText: 'Copied as text, with no tie to where it came from.',
    addressCopied: 'Address copied. Paste it into a paragraph or alone on a line to embed it there.',
  },
  cm: {
    embedded: (ref) => `Embedded ${ref}`,
    emptyBlock: 'Empty block',
    notSaved: 'The comment could not be saved. The text stays in the field.',
    notChanged: 'The comment could not be changed.',
    notDeleted: 'The comment could not be deleted.',
    reply: 'Reply',
    reopen: 'Reopen',
    resolve: 'Resolve',
    edit: 'Edit',
    askDelete: 'Delete? Yes',
    remove: 'Delete',
    edited: '· edited',
    resolved: 'resolved',
    change: 'Change the comment, then Enter',
    resolvedBy: (who, at) => `Resolved by ${who}, ${at}`,
    title: 'Comments',
    wholePage: 'The whole page',
    gone: 'A block that is gone',
    replyHint: 'Reply, then Enter',
    none: 'No comments on this yet.',
    write: 'Write a comment',
    writeHint: 'Write a comment, then Enter',
    readOnly: 'Others may only read here, so comments can be read, not added.',
    blockGone: 'This block is gone. Its comments stay and can still be answered.',
    elsewhere: 'Elsewhere on this page',
    perBlock: 'A comment can also belong to one block: click the speech bubble beside it, or the one in its bar while editing.',
    openOnBlock: (n) => `${n} open ${n === 1 ? 'comment' : 'comments'} on this block`,
    onBlock: 'Comment on this block',
  },
  ways: {
    aPage: 'a page',
    thePage: (page) => `The page ${page}`,
    section: (b, page) => `The section of #${b} in ${page}`,
    part: (t, page) => `Part #${t} in ${page}`,
    block: (b, page) => `Block #${b} in ${page}`,
    title: 'Used elsewhere',
    choose: 'Choose what happens where it is used. Nothing is chosen for you.',
    hidden: ' Pages you may not change keep a note that it is gone, and their owners are told.',
    usedIn: (list) => `Used in ${list}`,
    unseen: (n) => `${n} ${n === 1 ? 'page' : 'pages'} you cannot see`,
    everywhere: 'Delete everywhere',
    copies: 'A copy in every use',
    master: 'New master',
    noUse: 'No use you may change',
    masterIn: 'New master in…',
    same: 'The same for all',
    needWay: 'Choose a way for each',
    remove: 'Delete',
    keep: 'Keep it',
  },
  trash: {
    title: 'Trash',
    path: 'not a file, what was deleted',
    place: 'Workspace',
    only: 'Only you: what you deleted, and what was yours',
    entries: (n) => `${n} ${n === 1 ? 'entry' : 'entries'}`,
    loading: 'Loading…',
    empty: 'The trash is empty.',
    intro: 'What you deleted, and what was yours. Restore puts it back where it lay, at the end. What lay in something that is in the trash too comes back after that. After 30 days it goes for good by itself.',
    typeToEmpty: 'Type Trash to empty it',
    emptyGood: 'Empty it for good',
    emptyIt: 'Empty the trash',
    name: 'Name',
    where: 'Where it lay',
    deleted: 'Deleted',
    by: 'By',
    inTrash: ' (in the trash)',
    placeGone: 'What it lay in is in the trash: what is all yours comes back into your private notes, anything else after its place',
    restore: 'Restore',
    purgeAsk: 'Delete it for good',
    purge: 'Delete for good',
    typeName: 'Type its name to delete it for good',
    typeNameHint: (n) => `Type “${n}” to delete it for good`,
    emptied: 'The trash is empty of what was yours.',
    purged: 'Deleted for good.',
  },
  probs: {
    title: 'Problems',
    path: 'not a file, what does not resolve',
    only: 'Only you: in what you may see',
    count: (n) => `${n} problems`,
    none: 'Nothing is broken.',
    intro: 'Embeddings and links that find nothing, in the pages you may see, and what the folder source ran into. Each stays visible in its page until it is fixed.',
    pages: 'Pages',
    page: 'Page',
    block: 'Block',
    reference: 'Reference',
    why: 'Why',
    source: 'Folder source',
    file: 'File',
    problem: 'Problem',
    more: 'There are more blocks than were read.',
  },
  fv: {
    make: 'Make',
    newColl: 'New collection',
    files: 'Files',
    collName: 'Name of the collection',
    collHint: 'A collection of files of your own: the next step asks with whom to share it. Until then nobody else sees it.',
    roomOf: (used, limit) => `${used} of ${limit}`,
    used: (used) => `${used} used`,
    versions: (n) => `${n} versions`,
    open: (n) => `Open ${n}`,
    upload: 'Upload',
    newFolder: 'New folder',
    toUpload: 'Files to upload',
    everyone: 'Everyone reads this folder; its writers change it.',
    readOnly: 'You may only read here.',
    folderName: 'Name of the folder',
    emptyFolder: 'Empty. Upload files or drop them here.',
    store: 'the content store',
    failed: 'This file could not be loaded.',
    loadingPreview: 'Loading the preview…',
    pdfPreview: 'PDF preview',
    noPreview: (type) => `No preview of ${type}. Download it to open it.`,
    wider: 'after reading what fewer may read',
    download: 'Download',
    restore: 'Restore',
    checked: 'Checked',
    asFolder: 'As its folder',
    stat: (size, n) => `${size} · ${n} ${n === 1 ? 'version' : 'versions'}`,
    samba: (who) => `Open over Samba by ${who}: the web changes nothing of it until it is closed.`,
    uploadNew: 'Upload a new version',
    toTrash: 'Move to the trash',
    newVersion: 'New version',
    versionsTitle: 'Versions',
    version: 'Version',
    when: 'When',
    who: 'Who',
    size: 'Size',
    forEditors: 'Versions are for whoever may edit this file.',
    usedIn: 'Used in',
    unused: 'No page shows or links to this file yet.',
    pdfShown: (shown, pages) => `The first ${shown} of ${pages} pages. Download the file for all of them.`,
    pdfFailed: 'The preview could not be drawn. Download the file to open it.',
    attachments: 'Attachments',
    toFiles: 'Move to the files',
    broke: 'the connection broke, choose the file again to resume',
    waiting: (n) => `waiting to resume (${n})`,
    finishing: 'finishing',
    uploading: 'uploading',
    folderLoading: 'Loading the folder…',
    folderFailed: 'This folder could not be loaded.',
    folderTable: (n) => `Content of ${n}`,
    path: (p) => `In Files: ${p}`,
    name: 'Name',
    changed: 'Changed',
    by: 'By',
    tags: 'Tags',
    entries: (n) => `${n} ${n === 1 ? 'entry' : 'entries'}`,
  },
  refused: (x, more) => `Not saved from the share: ${x.library}/${x.path}, ${x.why}${more ? `, and ${more} more` : ''}. It stays there without a version; see Profile.`,
  /* The controls and notes of the made-up documents; their content stays English. */
  demo: {
    line: 'Line',
    space: 'Space',
    files: 'Files',
    imagesNote: 'These images lie in a folder on the disk. This collection only shows them.',
    below: 'Below this document',
    openOverview: (n) => `Open the overview, ${n}`,
    noOverview: 'No overview yet: a page of the kind overview in here shows on top.',
    loadingOverview: 'Loading the overview…',
    done: (n, all) => `${n} of ${all} done`,
    cards: '6 cards in 3 columns',
    boardNote: 'A board is another view of a list, so the to-do list above could show like this too. Dragging cards comes with M-6.',
    columns: ['To do', 'Doing', 'Done'],
    player: 'Video player',
    playerNote: 'The file lies on the share. The browser plays it, nothing is copied.',
    slide: (n, all) => `Slide ${n} of ${all}`,
    slides: 'Slides',
    slidesNote: 'Read-only preview. To edit, open the file in PowerPoint or LibreOffice over the share.',
    notes: (n) => `${n} notes`,
    windowTitle: 'Window and tabs: keep as a tab, a new column, opened before',
    windowAria: 'Window and tabs',
    thisWeek: 'This week',
    weekStat: '31:40 this week',
    notAFilePrivate: 'not a file, private',
    clockIn: 'Clock in',
    clockOut: 'Clock out, running since 08:02',
    timeCols: ['Day', 'In', 'Out', 'Break', 'Hours'],
    emptyList: 'Empty. Use + in nav3.',
    isDone: 'done',
    isOpen: 'open',
    due: 'Due',
    list: 'List',
    weekdays: ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'],
    month: 'November 2026',
    allCalendars: 'All calendars',
    calendar: 'Calendar',
    entries: (n) => `${n} ${n === 1 ? 'entry' : 'entries'}`,
    sharedCals: 'Shared calendars from documents come with M-18.',
    when: 'When',
    importCal: 'Import a calendar',
    notAFile: 'not a file',
    nothing: 'nothing imported',
    dropCal: 'Drop a calendar file here',
    chooseFile: 'Choose a file',
    calUrlHint: 'Or the address of a calendar to keep reading from',
    calUrl: 'Calendar address',
    calNote: 'An imported calendar appears in nav2 next to your own, and can be sorted there.',
    privateNotes: 'not a file, private notes',
    inDatabase: 'not a file, lives in the database',
    netNote: ['The page', 'Network plan', 'can embed this range, and a value can come from an address.'],
    netCols: ['Address', 'Name', 'Kind', 'Note'],
    used: (s) => `${s} used`,
    bookmarkPath: 'not a file, a bookmark',
    thirdParty: 'Nothing is loaded from the site, so no preview and no icon reach a third party. The link opens in a new browser tab.',
    importBm: 'Import bookmarks',
    dropBm: 'Drop the HTML file of your browser here',
    bmNote: 'Folders stay folders and links already there are skipped. Firefox, Chrome, Edge and Safari all export this format.',
    newsPath: 'not a file, from a feed',
    newsNote: 'Save it as a document, or send it to a collection, comes with the news module.',
    subscribe: 'Subscribe to a feed',
    later: 'later',
    feedHint: 'Address of an RSS or Atom feed',
    feedAria: 'Feed address',
    feedNote: 'Later: feeds, and maybe pages that change. Every user has their own.',
    linksPath: 'not a file, a folder in the workspace',
    oneLink: '1 link',
    oneEntry: '1 entry',
    onlyYou: 'Only you',
    everyone: 'Everyone signed in',
    ops: 'Group ops',
    opsInherited: 'Group ops, inherited',
    teamInherited: 'Project team, inherited',
    novDay: (d) => `Nov ${d}, 2026`,
    collectionPath: 'not a file, a collection',
    workspace: 'Workspace',
    embedded: 'Embedded',
    folderSource: 'A folder of the folder source.',
  },
});
const DM=TX.demo;
const TYPE = new Proxy({folder:['folder',TX.types.folder],page:['page',TX.types.page],table:['table',TX.types.table],excel:['excel',TX.types.excel],images:['images',TX.types.images],view:['view',TX.types.view],db:['db',TX.types.db]},
  {get:(o,k)=>k in o||typeof k!=='string'?o[k]:['page',esc(k)]});
const LOGO = 'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxNzU4IDE3NTgiIHJvbGU9ImltZyIgYXJpYS1sYWJlbD0iVW5kZXJEb2MiPjx0aXRsZT5VbmRlckRvYzwvdGl0bGU+PHN0eWxlPnBhdGh7ZmlsbDojMDAwfUBtZWRpYSAocHJlZmVycy1jb2xvci1zY2hlbWU6ZGFyayl7cGF0aHtmaWxsOiNmZmZ9fTwvc3R5bGU+PHBhdGggZmlsbC1ydWxlPSJldmVub2RkIiBkPSJNNjg2IDQ5TDcwMSA1MFE3MTYgNTAgNzE5IDUxTDcxOSA1MVE3MjIgNTIgNzIzIDU0TDcyMyA1NFE3MjUgNTYgNzI2IDU4TDcyNiA1OFE3MjcgNjAgNzI3IDE1MEw3MjggMjk0TDczMCAyOTdMNzY2IDI5N0w3NjcgMjk4UTc2OCAyOTggNzc2IDI5OUw3NzYgMjk5UTc4NCAzMDAgNzkyIDMwMkw3OTIgMzAyUTgwMCAzMDUgODEzIDMxMkw4MTMgMzEyUTgyNiAzMjAgODQyIDMzNEw4NDIgMzM0UTg1NiAzNDcgODU5IDM1MUw4NTkgMzUxUTg2MiAzNTQgODYyIDM1OEw4NjIgMzYwTDgyNyAzOTZRNzkyIDQzMCA3ODkgNDM1TDc4OSA0MzVRNzg2IDQ0MCA3ODMgNDQ4TDc4MyA0NDhRNzgwIDQ1OCA3ODAgNDY1TDc3OSA0NzJMNzc4IDQ3NEw3NzggNDg2TDc3NyA0ODZMNzc3IDUwMkw3NzYgNTAyTDc3NiA1NDRMNzc3IDU0Nkw3NzcgNTUwUTc3NyA1NTQgNzgwIDU3Mkw3ODAgNTcyUTc4NCA1OTAgNzg4IDYwMEw3ODggNjAwUTc5MSA2MTAgNzk3IDYyM0w3OTcgNjIzUTgwMyA2MzYgODEyIDY0OEw4MTIgNjQ4UTgyMiA2NjIgODMzIDY3Mkw4MzMgNjcyUTg0NCA2ODMgODU4IDY5Mkw4NTggNjkyUTg3MiA3MDEgODg2IDcwOEw4ODYgNzA4UTkwMCA3MTQgOTE0IDcxOEw5MTQgNzE4UTkzMCA3MjMgOTQyIDcyNUw5NDIgNzI1UTk1NiA3MjcgOTU2IDcyOEw5NTYgNzI4TDk3NiA3MjlMOTc2IDczMEwxMDE4IDczMEwxMDIwIDcyOUwxMDMwIDcyOUwxMDMwIDcyOFExMDMwIDcyOCAxMDQwIDcyN0wxMDQwIDcyN1ExMDUwIDcyNiAxMDU2IDcyNEwxMDU2IDcyNFExMDYyIDcyMyAxMDYzIDcyM0wxMDY1IDcyNEwxMDY0IDcyNlExMDYyIDcyOCAxMDU2IDc0NEwxMDU2IDc0NFExMDUwIDc2MCAxMDQzIDc3NkwxMDQzIDc3NlExMDM2IDc5MiAxMDMyIDgwMkwxMDMyIDgwMlExMDI4IDgxNCAxMDI2IDgxNkwxMDI2IDgxNlExMDI1IDgxOCAxMDIzIDgyNEwxMDIzIDgyNFExMDIxIDgzMCAxMDA5IDg1OEwxMDA5IDg1OFE5OTcgODg2IDk5NiA4OTBMOTk2IDg5MFE5OTUgODkyIDk5NSA4OTZMOTk1IDg5NlE5OTUgOTAwIDk5NiA5MDJMOTk2IDkwMlE5OTcgOTA0IDk5OSA5MDdMOTk5IDkwN1ExMDAyIDkxMCAxMDQwIDkyNkwxMDQwIDkyNlExMDc4IDk0MSAxMDgwIDk0MkwxMDgwIDk0MlExMDgyIDk0NCAxMTA3IDk1NEwxMTA3IDk1NFExMTMyIDk2MyAxMTQwIDk2N0wxMTQwIDk2N1ExMTQ4IDk3MSAxMTY2IDk3OEwxMTY2IDk3OFExMTg0IDk4NCAxMTg2IDk4NEwxMTg2IDk4NFExMTkwIDk4NCAxMjc3IDk2MkwxMzMwIDk0OFExNDE4IDkyNiAxNDIxIDkyNEwxNDIxIDkyNFExNDI0IDkyMiAxNDMwIDkxNkwxNDMwIDkxNlExNDM1IDkxMCAxNDM4IDkwMEwxNDM4IDkwMFExNDQyIDg4OCAxNDQyIDg4MkwxNDQyIDg4MlExNDQzIDg3NiAxNDQ0IDg3MkwxNDQ0IDg3MlExNDQ1IDg2OCAxNDQ1IDg2MUwxNDQ1IDg2MVExNDQ1IDg1NCAxNDQwIDg0MEwxNDQwIDg0MFExNDM1IDgyNiAxNDI4IDgxMkwxNDI4IDgxMlExNDIwIDc5OCAxNDEzIDc5MEwxNDEzIDc5MFExNDA2IDc4MiAxMzgzIDc2MEwxMzgzIDc2MFExMzYwIDczOCAxMzU4IDczNEwxMzU4IDczNFExMzU2IDcyOCAxMzU2IDcwOUwxMzU2IDcwOVExMzU3IDY5MCAxMzU4IDY4OEwxMzU4IDY4OFExMzU4IDY4OCAxMzgxIDY3MUwxMzgxIDY3MVExNDA0IDY1NCAxNDA4IDY1MkwxNDA4IDY1MlExNDEwIDY1MSAxNDIyIDY1MEwxNDMyIDY1MEwxNDM0IDY0OUwxNDY2IDY0OFExNTAwIDY0OCAxNTE5IDY1NkwxNTE5IDY1NlExNTM4IDY2NCAxNTQyIDY2N0wxNTQyIDY2N1ExNTQ1IDY3MCAxNTQ2IDY3M0wxNTQ2IDY3M1ExNTQ4IDY3NiAxNTQ4IDcwMkwxNTQ4IDcwMlExNTQ4IDcyNiAxNTQ4IDcyOUwxNTQ4IDcyOVExNTQ3IDczMiAxNTM2IDc1NkwxNTM2IDc1NlExNTI0IDc4MCAxNTE5IDc5NUwxNTE5IDc5NVExNTE0IDgxMCAxNTE0IDgxMkwxNTE0IDgxMlExNTE0IDgxNCAxNTEyIDgyNEwxNTEyIDgyNFExNTA5IDgzNCAxNTA4IDgzOUwxNTA4IDgzOVExNTA4IDg0NCAxNTA3IDg0OEwxNTA3IDg0OFExNTA2IDg1MCAxNTA2IDg1M0wxNTA2IDg1M1ExNTA2IDg1NiAxNTA1IDg1OEwxNTA1IDg1OFExNTA0IDg2MiAxNTA0IDg2NEwxNTA0IDg2NFExNTA0IDg2NiAxNTAwIDg4NEwxNTAwIDg4NFExNDk3IDkwMiAxNDk0IDkyMUwxNDk0IDkyMVExNDkxIDk0MCAxNDg5IDk0NkwxNDg5IDk0NlExNDg3IDk1MiAxNDg1IDk1NkwxNDg1IDk1NlExNDgzIDk2MCAxNDc3IDk2NUwxNDc3IDk2NVExNDcwIDk3MSAxNDY0IDk3NEwxNDY0IDk3NFExNDU4IDk3NiAxNDQ1IDk3OEwxNDQ1IDk3OFExNDMyIDk4MSAxNDI2IDk4M0wxNDI2IDk4M1ExNDIwIDk4NSAxNDE4IDk4NUwxNDE4IDk4NVExNDE2IDk4NSAxMzkzIDk5MUwxMzkzIDk5MVExMzcwIDk5NyAxMzY4IDk5N0wxMzY4IDk5N1ExMzY2IDk5NyAxMzUyIDEwMDFMMTM1MiAxMDAxUTEzMzggMTAwNSAxMzM2IDEwMDVMMTMzNiAxMDA1UTEzMzQgMTAwNSAxMzE5IDEwMDlMMTMxOSAxMDA5UTEzMDQgMTAxMyAxMzAyIDEwMTNMMTMwMiAxMDEzUTEzMDAgMTAxMyAxMjgyIDEwMThMMTI4MiAxMDE4UTEyNjQgMTAyMyAxMjYyIDEwMjNMMTI2MiAxMDIzUTEyNjAgMTAyMyAxMjM4IDEwMjhMMTIzOCAxMDI4UTEyMTYgMTAzNCAxMjA5IDEwMzhMMTIwOSAxMDM4UTEyMDIgMTA0MSAxMTk3IDEwNDZMMTE5NyAxMDQ2UTExOTIgMTA1MiAxMTg1IDEwNjRMMTE4NSAxMDY0UTExNzggMTA3NiAxMTc2IDEwODJMMTE3NiAxMDgyUTExNzMgMTA4OCAxMTcyIDEwOTZMMTE3MiAxMDk2UTExNzAgMTEwMiAxMTcwIDExMTZMMTE2OSAxMTMwTDExNjggMTEzMkwxMTY5IDE0NjBMMTE1MyAxNDcyUTExMzYgMTQ4MyAxMTI0IDE0OTFMMTEyNCAxNDkxUTExMTAgMTQ5OSAxMDk5IDE1MDdMMTA5OSAxNTA3UTEwODggMTUxNSAxMDg0IDE1MTdMMTA4NCAxNTE3UTEwODAgMTUxOSAxMDUwIDE1MzlMMTA1MCAxNTM5UTEwMjIgMTU1OSAxMDAyIDE1NzFMMTAwMiAxNTcxUTk4MiAxNTgzIDk4MSAxNTg0TDk4MSAxNTg0UTk4MCAxNTg2IDkwNCAxNjM2TDc5NCAxNzA5TDc5MiAxNzA4UTc5MCAxNzA4IDc4MiAxNzAyTDc4MiAxNzAyUTc3NCAxNjk2IDczMCAxNjY1TDczMCAxNjY1UTY4NiAxNjM0IDY0NCAxNjAzTDY0NCAxNjAzUTYwMiAxNTcyIDU5NiAxNTY4TDU5NiAxNTY4UTU5MCAxNTY0IDU2OCAxNTQ4TDU2OCAxNTQ4UTU0NiAxNTMxIDUyOSAxNTIwTDUyOSAxNTIwUTUxMiAxNTA4IDUxMCAxNTA2TDUxMCAxNTA2UTUwOCAxNTA0IDQ3NCAxNDgwTDQ3NCAxNDgwUTQ0MCAxNDU2IDQyNiAxNDQ0TDQyNiAxNDQ0UTQxMCAxNDMzIDMzNyAxMzgxTDMwNSAxMzU3UTIzMiAxMzA1IDIyMSAxMjk2TDIxMCAxMjg4TDIxMSAxMjg1UTIxMiAxMjgyIDIyNiAxMjYyTDIyNiAxMjYyUTI0MCAxMjQyIDI1MSAxMjI4TDI1MSAxMjI4UTI2MiAxMjE0IDMxNCAxMTQwTDM2NiAxMDY5UTQxOCA5OTYgNDIwIDk5M0w0MjAgOTkzUTQyMSA5OTAgNDIyIDk4NEw0MjIgOTg0UTQyNCA5NzggNDI4IDk0OEw0MjggOTQ4UTQzMSA5MTggNDMyIDkxN0w0MzIgOTE2TDQzMiA5MTRRNDMyIDkxMCA0MzQgOTAzTDQzNCA5MDNRNDM1IDg5NiA0MzUgODkyTDQzNSA4ODhMNDM2IDg4OFE0MzYgODg4IDQzOCA4NzBMNDM4IDg3MFE0NDAgODUyIDQ0MiA4NDRMNDQyIDg0NFE0NDMgODM2IDQ0NSA4MThMNDQ1IDgxOFE0NDcgNzk4IDQ0OCA3OThMNDQ4IDc5OFE0NDggNzk4IDQ1MCA3ODRMNDUwIDc4NFE0NTEgNzcwIDQ1MiA3NjlMNDUyIDc2OEw0NTIgNzY2UTQ1MiA3NjIgNDU0IDc1NUw0NTQgNzU1UTQ1NSA3NDggNDU2IDc0MEw0NTYgNzMyTDQ1NiA3MzJRNDU3IDczMiA0NTkgNzE0TDQ1OSA3MTRRNDYxIDY5NiA0NjIgNjk1TDQ2MiA2OTRMNDYyIDY4OEw0NjMgNjg4TDQ2MyA2ODRRNDYzIDY4MiA0NjQgNjc0TDQ2NCA2NzRRNDY2IDY2NiA0NjggNjQ0TDQ2OCA2NDRRNDcxIDYyMiA0NzIgNjIyTDQ3MiA2MjJRNDcyIDYyMiA0NzQgNjAyTDQ3NCA2MDJRNDc3IDU4MiA0NzggNTgxTDQ3OCA1ODBMNDc4IDU3Mkw0NzkgNTcyTDQ3OSA1NjRMNDgwIDU2Mkw0ODAgNTU4UTQ4MCA1NTQgNDgxIDU1MEw0ODIgNTQ0TDQ4MCA1NDJRNDc5IDU0MCA0MjAgNDgwTDQyMCA0ODBRMzYwIDQyMiAzNTcgNDE2TDM1NyA0MTZRMzU0IDQxMiAzNTIgNDA2TDM1MiA0MDZRMzUxIDQwMiAzNTEgMzk0TDM1MSAzOTRRMzUxIDM4NiAzNTMgMzc5TDM1MyAzNzlRMzU1IDM3MiAzNTcgMzY4TDM1NyAzNjhRMzU5IDM2NCA0MjMgMzAxTDU5MyAxMzFRNjU2IDY3IDY2NiA1OUw2NjYgNTlRNjc0IDUxIDY4MCA1MEw2ODAgNTBRNjg0IDUwIDY4NSA1MEw2ODYgNDlaTTExOTAgMTEwTDEyMDAgMTEwUTEyMDggMTEwIDEyMTQgMTEyTDEyMTQgMTEyUTEyMjAgMTEzIDEyMzAgMTE4TDEyMzAgMTE4UTEyNDAgMTIzIDEyNDIgMTI0TDEyNDMgMTI2TDEyNDMgMTI4TDEyNDAgMTMxUTEyMzYgMTM0IDEyMzMgMTM2TDEyMzMgMTM2UTEyMzAgMTM3IDEyMjUgMTQwTDEyMjUgMTQwUTEyMjAgMTQzIDEyMDMgMTUyTDEyMDMgMTUyUTExODYgMTYwIDExNzEgMTY4TDExNzEgMTY4UTExNTYgMTc2IDExNTQgMTc4TDExNTQgMTc4UTExNTIgMTgwIDExNTAgMTgyTDExNTAgMTgyUTExNDkgMTg0IDExNDggMTg4TDExNDggMTkyTDExNDkgMTkyTDExNDkgMjA4TDExNTAgMjA4TDExNTAgMjI0TDExNTEgMjI2TDExNTMgMjY4TDExNTQgMjY4TDExNTcgMzI0TDExNTggMzI2TDExNTggMzMwUTExNTggMzM0IDExNTYgMzM3TDExNTQgMzQwTDEwODQgMzQyUTEwMTQgMzQzIDk3NSAzMzFMOTc1IDMzMVE5MzYgMzE5IDkzNSAzMTlMOTM1IDMxOVE5MzQgMzE5IDkzMiAzMThMOTMyIDMxOFE5MzAgMzE3IDkxMCAzMTJMOTEwIDMxMlE4OTIgMzA3IDg4OCAzMDZMODg4IDMwNlE4ODQgMzA0IDg4MyAzMDRMODgzIDMwNFE4ODIgMzA0IDg3OCAzMDJMODc4IDMwMlE4NzQgMzAxIDg3MyAzMDFMODczIDMwMVE4NzIgMzAxIDg2NiAyOTlMODY2IDI5OVE4NjIgMjk3IDg1OSAyOTRMODU2IDI5Mkw4NTYgMjkwUTg1NiAyOTAgODY2IDI2OUw4NjYgMjY5UTg3NyAyNDggODg4IDIyOUw4ODggMjI5UTg5OSAyMTAgOTA3IDE5NEw5MDcgMTk0UTkxNSAxNzggOTIxIDE2OUw5MjEgMTY5UTkyNyAxNjAgOTMzIDE1Nkw5MzMgMTU2UTkzOCAxNTEgOTQ0IDE0OEw5NDQgMTQ4UTk1MCAxNDYgOTY0IDE0NEw5NjQgMTQ0UTk3NiAxNDIgOTc3IDE0Mkw5NzcgMTQyUTk3OCAxNDEgOTkxIDE0MEw5OTEgMTQwUTEwMDQgMTM4IDEwMDggMTM3TDEwMDggMTM3UTEwMTIgMTM2IDEwNDkgMTMxTDEwNDkgMTMxUTEwODYgMTI2IDEwOTcgMTI0TDEwOTcgMTI0UTExMDggMTIyIDExMTEgMTIyTDExMTEgMTIyUTExMTQgMTIyIDExMTggMTIxTDExMTggMTIxUTExMjIgMTIwIDExMzggMTE4TDExMzggMTE4UTExNTYgMTE2IDExNTYgMTE2TDExNTYgMTE2UTExNTYgMTE1IDExNjYgMTE0TDExNjYgMTE0UTExNzYgMTEzIDExNzkgMTEyTDExNzkgMTEyUTExODIgMTExIDExODYgMTExTDExOTAgMTExTDExOTAgMTEwWk0xMTUwIDM4NkwxMjA4IDM4NkwxMjA4IDM4N0wxMjc2IDM4OEwxMjc2IDM4OUwxMjkyIDM4OUwxMjk0IDM5MEwxMzA2IDM5MEwxMzA4IDM5MUwxMzIwIDM5MUwxMzIwIDM5MkwxMzM0IDM5MkwxMzM0IDM5M0wxMzQ2IDM5M0wxMzQ4IDM5NEwxNDA2IDM5OEwxNDA4IDM5OUwxNDEyIDM5OVExNDE2IDM5OSAxNDE5IDQwMEwxNDE5IDQwMFExNDIyIDQwMiAxNDQ2IDQyNUwxNDQ2IDQyNVExNDcwIDQ0OCAxNDcyIDQ1MkwxNDcyIDQ1MlExNDc0IDQ1NiAxNDc0IDQ5OUwxNDczIDU0MkwxNDcyIDU0MkwxNDcyIDU1NVExNDcxIDU2OCAxNDcwIDU3NEwxNDcwIDU3NFExNDY4IDU4MCAxNDY2IDU4NkwxNDY2IDU4NlExNDY0IDU5MCAxNDYyIDU5NEwxNDYyIDU5NFExNDYwIDU5OCAxNDU3IDYwMUwxNDU3IDYwMVExNDU0IDYwNCAxNDUwIDYwNkwxNDUwIDYwNlExNDQ2IDYwNyAxNDQwIDYwN0wxNDQwIDYwN1ExNDM0IDYwNyAxNDI1IDYwNEwxNDI1IDYwNFExNDE2IDYwMSAxNDA4IDYwMEwxNDA4IDYwMFExNDAwIDU5OCAxMzk4IDU5N0wxMzk4IDU5N1ExMzk2IDU5NiAxMzU4IDU4NkwxMzU4IDU4NlExMzIwIDU3NyAxMzE4IDU3NkwxMzE4IDU3NlExMzE2IDU3NSAxMzA2IDU3M0wxMzA2IDU3M1ExMjk2IDU3MSAxMjg4IDU2OEwxMjg4IDU2OFExMjgwIDU2NiAxMjc4IDU2NkwxMjc4IDU2NlExMjc2IDU2NiAxMjY4IDU2NEwxMjY4IDU2NFExMjYwIDU2MSAxMjU3IDU1OEwxMjU3IDU1OFExMjU0IDU1NiAxMjUwIDU1MkwxMjUwIDU1MlExMjQ3IDU0OCAxMjQ0IDU0MUwxMjQ0IDU0MVExMjQxIDUzNCAxMjQwIDQ5OEwxMjM5IDQ2MkwxMTkwIDQ2M0wxMTkwIDQ2NEwxMTc5IDQ2NEwxMTc4IDQ5MEwxMTc3IDQ5MEwxMTc3IDUyMkwxMTc2IDUyNEwxMTc1IDU0NkwxMTc0IDU0OEwxMTc0IDU1MFExMTc0IDU1NCAxMTcyIDU2NEwxMTcyIDU2NFExMTcwIDU3NCAxMTY2IDU4NkwxMTY2IDU4NlExMTYxIDYwMCAxMTU0IDYxMUwxMTU0IDYxMVExMTQ4IDYyMiAxMTQ0IDYyN0wxMTQ0IDYyN1ExMTQxIDYzMiAxMTM0IDYzOEwxMTM0IDYzOFExMTI4IDY0NSAxMTE2IDY1M0wxMTE2IDY1M1ExMTA2IDY2MSAxMDk4IDY2NUwxMDk4IDY2NVExMDkwIDY2OSAxMDc4IDY3NEwxMDc4IDY3NFExMDY2IDY3OCAxMDU2IDY4MEwxMDU2IDY4MFExMDQ0IDY4MyAxMDM4IDY4NEwxMDMwIDY4NEwxMDMwIDY4NUw5ODIgNjg2TDk4MCA2ODVMOTY2IDY4NUw5NjQgNjg0TDk1NyA2ODRROTUwIDY4MyA5MzMgNjc4TDkzMyA2NzhROTE2IDY3NCA5MDQgNjY4TDkwNCA2NjhRODkwIDY2MiA4ODEgNjU2TDg4MSA2NTZRODcyIDY0OSA4NjIgNjQwTDg2MiA2NDBRODUzIDYzMCA4NDggNjI0TDg0OCA2MjRRODQ0IDYxOCA4MzggNjA4TDgzOCA2MDhRODMzIDU5OCA4MzAgNTg4TDgzMCA1ODhRODI2IDU3OCA4MjQgNTY3TDgyNCA1NjdRODIxIDU1NiA4MjAgNTQ4TDgyMCA1NDBMODE5IDU0MEw4MTkgNTE2TDgyMCA1MTZMODIxIDQ5M1E4MjIgNDcwIDgyMiA0NjhMODIyIDQ2OFE4MjMgNDY2IDgyNiA0NjFMODI2IDQ2MVE4MjggNDU2IDg1OSA0MjZMODU5IDQyNlE4OTAgMzk2IDg5MyAzOTRMODkzIDM5NFE4OTYgMzkzIDkwNiAzOTNMOTE0IDM5M0w5MTYgMzkyTDEwMTQgMzkwTDEwMTQgMzg5TDEwNTIgMzg5TDEwNTIgMzg4TDExNDggMzg3TDExNTAgMzg2Wk0xMDQ0IDQzOEwxMDQ0IDQzOUwxMDEyIDQzOUwxMDEwIDQ0MEw5NzggNDQwTDk3OCA0NDFMOTM0IDQ0Mkw5MzQgNDQzTDkzMCA0NDNROTI2IDQ0MyA5MjIgNDQ1TDkyMiA0NDVROTE2IDQ0NyA5MDMgNDYwTDkwMyA0NjBRODkwIDQ3MiA4OTAgNDc0TDg5MCA0NzRRODg5IDQ3NiA4ODggNDg0TDg4OCA0OTJMODg5IDQ5NEw4ODkgNTA4TDg5MCA1MTBMODkwIDUyNEw4OTEgNTI0TDg5MSA1NDBMODk0IDU0MUw4OTQgNTQwUTg5NiA1MzkgOTA2IDUzNEw5MDYgNTM0UTkxOCA1MjggOTUyIDUwOEw5NTIgNTA4UTk4NiA0ODcgMTAyOCA0NjRMMTAyOCA0NjRRMTA3MCA0NDAgMTA3MCA0MzlMMTA3MCA0MzhMMTA0NCA0MzhaTTU1MCA4MTZMNTUwIDgxN1E1NTAgODE4IDU1MSA4MjBMNTUxIDgyMFE1NTIgODIyIDU1OCA4NDRMNTU4IDg0NFE1NjMgODY2IDU2NCA4NjhMNTY0IDg2OFE1NjUgODcwIDU3NiA5MTZMNTc2IDkxNlE1ODggOTYyIDU4OSA5NjRMNTg5IDk2NFE1OTAgOTY2IDU5NCA5ODJMNTk0IDk4MlE1OTcgOTk2IDU5OCA5OThMNTk4IDk5OFE1OTkgMTAwMCA2MDAgMTAwNEw2MDAgMTAwNFE2MDAgMTAwOCA2MDEgMTAxMEw2MDEgMTAxMFE2MDIgMTAxMiA2MDggMTAzM0w2MTQgMTA1NEw2MjEgMTA1NlE2MjggMTA1NyA2MzQgMTA1N0w2NDAgMTA1N0w2NDAgMTA1OEw2NjQgMTA1OUw2NjQgMTA2MEw2NzggMTA2MEw2ODAgMTA2MUw2OTQgMTA2MUw2OTQgMTA2Mkw3MDYgMTA2Mkw3MDggMTA2M0w3MTggMTA2M0w3MjAgMTA2NEw3MzIgMTA2NEw3MzIgMTA2NUw3NDQgMTA2NUw3NDQgMTA2Nkw3NTkgMTA2N1E3NzQgMTA2OCA3ODAgMTA3MEw3ODAgMTA3MFE3ODYgMTA3MiA4MzUgMTA5Mkw4ODMgMTExMkw4ODMgMTExMVE4ODIgMTExMCA4NTIgMTA4N0w4NTIgMTA4N1E4MjAgMTA2NCA4MDcgMTA1M0w4MDcgMTA1M1E3OTQgMTA0MiA3OTAgMTA0MEw3OTAgMTA0MFE3ODYgMTAzNyA3NjYgMTAzMkw3NjYgMTAzMlE3NDggMTAyOCA3MzggMTAyNkw3MzggMTAyNlE3MjggMTAyNSA3MjYgMTAyNEw3MjYgMTAyNFE3MjQgMTAyMyA3MTYgMTAyMkw3MTYgMTAyMlE3MTAgMTAyMSA3MDcgMTAyMEw3MDcgMTAyMFE3MDQgMTAxOSA2ODAgMTAxNEw2NTQgMTAwOUw2MzkgOTgyUTYyNCA5NTQgNjE0IDkzNEw2MTQgOTM0UTYwMyA5MTIgNTk2IDkwMkw1OTYgOTAyUTU5MCA4OTAgNTgxIDg3Mkw1ODEgODcyUTU3MiA4NTQgNTYxIDgzNUw1NTAgODE2WiIvPjwvc3ZnPgo=';

/* Made-up example content */
const P = (intro, ...secs) => ({intro, secs});
/* i18n:mock */
const D = {
  net:{t:'folder',n:'Network',kids:['plan','tickets'],path:'operations/network/',why:'Default roles for everything below.',vis:'Group ops'},
  plan:{t:'page',n:'Network plan',w:'wide',kids:['vlans','ports'],path:'operations/network/plan.md',by:'A. Keller',ch:'today 09:41 by A. Keller',vis:'Group ops, inherited',
    uses:{ext:['vendor manual'],int:['VLAN list','On-call handbook'],data:['Site photos'],vals:['router.ip','tower.height'],db:['Inventory · Open tickets']},usedIn:['On-call handbook','Tower 50 m'],
    doc:P('The site has one router, two core switches and a radio link on the tower.',['Overview','<p>The router sits at <code>192.0.2.1</code> (value <code>{{router.ip}}</code>). The tower is <code>50 m</code> high (value <code>{{tower.height}}</code>), which sets the range of the radio link.</p><div class="alert"><section>Mermaid diagrams come with M-3. They render here, inside the same window.</section></div>'],['Core switches','<p>Both core switches form one stack. See <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="ports">Switch ports</a>.</p><div class="table-container"><table class="table"><tr><th>Name</th><th>Room</th><th>Uplink</th></tr><tr><td>core-a</td><td>Server room</td><td>10 Gbit</td></tr><tr><td>core-b</td><td>Workshop</td><td>10 Gbit</td></tr></table></div>'],['Radio link','<p>The radio link runs from the tower to the gatehouse. Check it after every storm.</p><p>Keep a spare antenna in the workshop, and note each swap in the handbook.</p>'],['Open tickets','<p>This table comes from the view <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="tickets">Open tickets</a> and shows how old its data is.</p><div class="table-container"><table class="table"><tr><th>#</th><th>Title</th><th>Owner</th></tr><tr><td>412</td><td>Replace fan in core-b</td><td>A. Keller</td></tr><tr><td>415</td><td>Label patch panel</td><td>J. Roth</td></tr></table></div>'],['Change log','<p>2026-10-02: new uplink on core-b.</p><p>2026-09-14: radio link firmware.</p><p>2026-08-30: tower antenna replaced.</p>'])},
  vlans:{t:'page',n:'VLAN list',w:'slim',kids:[],path:'operations/network/plan/vlans.md',by:'A. Keller',ch:'Oct 28',vis:'Group ops, inherited',uses:{ext:[],int:['Network plan'],data:[],vals:[],db:[]},usedIn:['Network plan'],
    doc:P('Every VLAN on the site.',['Office','<p>VLAN 10, for desks and printers.</p>'],['Devices','<p>VLAN 20, for cameras and sensors.</p>'])},
  ports:{t:'table',n:'Switch ports',w:'wide',kids:[],path:'not a file, lives in the database',by:'J. Roth',ch:'yesterday',vis:'Group ops, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['Network plan'],
    tab:{note:'Native table: edit rows here, with history per row (M-6).',head:['Port','Device','VLAN','Status'],rows:[['1/1','core-b','trunk','up'],['1/2','camera gate','20','up'],['1/3','printer office','10','up'],['1/4','(free)','–','down'],['1/5','radio link','trunk','up']]}},
  tickets:{t:'view',n:'Open tickets',w:'wide',kids:[],path:'not a file, a saved query',by:'J. Roth',ch:'Oct 30',vis:'Group ops',uses:{ext:[],int:[],data:[],vals:[],db:['Inventory']},usedIn:['Network plan'],
    tab:{note:'From the database Inventory. Data is 4 minutes old (M-4).',head:['#','Title','Owner','Age'],rows:[['412','Replace fan in core-b','A. Keller','3 d'],['415','Label patch panel','J. Roth','1 d'],['416','Renew switch license','A. Keller','4 h']]}},
  logs:{t:'folder',n:'Site logs (11 children, stays closed)',kids:Array.from({length:11},(_,i)=>'log'+i),path:'operations/site-logs/',why:'More children than the limit below, so it does not open by itself.',vis:'Group ops'},
  hand:{t:'page',n:'On-call handbook',w:'slim',kids:['esc','cont'],path:'operations/on-call.md',by:'M. Sander',ch:'Oct 29',vis:'Everyone in the company',uses:{ext:['status page'],int:['Network plan'],data:[],vals:['router.ip'],db:[]},usedIn:[],
    doc:P('What to do when something breaks at night.',['First five minutes','<p>Open the <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="plan">Network plan</a> next to this page. Check the router at <code>192.0.2.1</code>.</p>'],['Who to call','<p>See the <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="cont">Contacts</a> table below this page.</p>'],['After the incident','<p>Write down what happened on the same day.</p>'])},
  esc:{t:'page',n:'Escalation',w:'slim',kids:[],path:'operations/on-call/escalation.md',by:'M. Sander',ch:'Oct 12',vis:'Everyone, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['On-call handbook'],doc:P('Who decides what, and when.',['Levels','<p>Level one fixes, level two decides.</p>'],['Times','<p>Fifteen minutes per level.</p>'])},
  cont:{t:'table',n:'Contacts',w:'slim',kids:[],path:'not a file, lives in the database',by:'M. Sander',ch:'Oct 20',vis:'Everyone, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['On-call handbook'],tab:{note:'Native table. A changed number shows on every page that embeds it.',head:['Name','Role','Phone'],rows:[['A. Keller','Network','+00 555 0101'],['J. Roth','Site','+00 555 0102'],['M. Sander','Lead','+00 555 0103']]}},
  tower:{t:'page',n:'Tower 50 m',w:'full',kids:['dims','photos'],path:'projects/tower.md',by:'J. Roth',ch:'Oct 31',vis:'Project team',uses:{ext:[],int:['Network plan'],data:['Tower dimensions','Site photos'],vals:['tower.height'],db:[]},usedIn:['Network plan'],
    doc:P('This page asks for the full width, so the left navigation hides while its window is active.',['Status','<p>The tower stands at <code>50 m</code>. Foundation and first segment are done.</p>'],['Dimensions','<p>From the named table in <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="dims">Tower dimensions</a>.</p>'],['Photos','<p>See <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="photos">Site photos</a>.</p>'])},
  dims:{t:'excel',n:'Tower dimensions',w:'wide',kids:[],path:'projects/tower/tower-dimensions.xlsx',by:'J. Roth (from the share log)',ch:'today 08:12 by J. Roth, over the share',vis:'Project team, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['Tower 50 m'],
    tab:{note:'Excel file on the share: open it in Excel or LibreOffice, and the web shows the same file. Share path: \\\\server\\projects\\tower\\tower-dimensions.xlsx (M-2).',head:['Segment','Height (m)','Diameter (m)'],rows:[['Base','12','4.2'],['Middle','20','3.4'],['Top','18','2.6']]}},
  photos:{t:'images',n:'Site photos',w:'wide',kids:[],path:'projects/tower/photos/',by:'J. Roth',ch:'Oct 18',vis:'Project team, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['Tower 50 m','Network plan']},
  inv:{t:'db',n:'Inventory',w:'wide',kids:['tickets2'],path:'not a file, a connection (Resources tab)',by:'A. Keller',ch:'Sep 02',vis:'Group ops',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:['Open tickets'],
    tab:{note:'A connection, placed here as well. It exists once: the Resources tab lists the same object.',head:['Table','Rows','Read only'],rows:[['devices','1,204','yes'],['tickets','318','yes'],['sites','14','yes']]}},
  tickets2:{t:'view',n:'Devices by site',w:'wide',kids:[],path:'not a file, a saved query',by:'A. Keller',ch:'Sep 03',vis:'Group ops, inherited',uses:{ext:[],int:[],data:[],vals:[],db:['Inventory']},usedIn:[],tab:{note:'A saved query below its database.',head:['Site','Devices'],rows:[['Main','842'],['Gatehouse','362']]}},
  n1:{t:'page',n:'Ideas for the workshop',w:'slim',kids:[],path:'not a file yet, private note',by:'you',ch:'today',vis:'Only you',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:[],doc:P('A private note, in your own collection.',['Shelves','<p>Move spare parts next to the door.</p>'],['Labels','<p>Print new ones.</p>'])},
};
/* i18n:mock */
for (let i=0;i<11;i++) D['log'+i]={t:'page',n:'Log week '+(30+i),w:'slim',kids:[],path:`operations/site-logs/week-${30+i}.md`,by:'J. Roth',ch:'Oct',vis:'Group ops, inherited',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:[],doc:P('Weekly site log.',['Work','<p>Routine checks.</p>'],['Notes','<p>Nothing unusual.</p>'])};
/* i18n:mock */
const C = [{id:'ops',n:'Operations',top:['net','logs','hand']},{id:'pro',n:'Projects',top:['tower','inv']},{id:'me',n:'My notes',top:['n1']}];
/* The reading mark (T-29): the contents of a window mark the section the reader is in, the last whose heading passed a
   line a little below the top of the window's scrolling section, as C22's toc does. One listener for every window; a
   redraw keeps the mark, the field at of the tab. */
function readingMark(sc){
  const i=+sc.dataset.sc,t=at(i);if(!t||!t.d)return;
  const marks=[...document.querySelectorAll(`.toc[data-reading="${i}"] a[data-id], [data-win="${i}"] [role="menuitem"][data-act="jump"]`)];
  if(!marks.length)return;
  const r=sc.getBoundingClientRect(),line=r.top+Math.min(160,sc.clientHeight*0.28);
  let cur=null;
  for(const id of [...new Set(marks.map(a=>a.dataset.id))]){const el=document.getElementById(id);if(el&&el.getBoundingClientRect().top<=line)cur=id;}
  cur=cur||marks[0].dataset.id;
  if(t.at===cur)return;
  t.at=cur;
  marks.forEach(a=>{if(a.dataset.id===cur)a.setAttribute('aria-current','true');else a.removeAttribute('aria-current');});
}
let readingPlanned=false;
document.addEventListener('scroll',e=>{const sc=e.target&&e.target.closest&&e.target.closest('section[data-sc]');if(!sc||readingPlanned)return;
  readingPlanned=true;requestAnimationFrame(()=>{readingPlanned=false;readingMark(sc);});},{capture:true,passive:true});
/* The automatic sections of a page (T-30): who links here, where it is embedded and what it embeds, on an overview the
   pages of its folder it does not lead to and the pages per tag. The server computes them for the reader when the page
   loads; they are never part of its text. */
function autoHtml(d){
  if(!d.auto||!d.auto.length)return '';
  /* A section the server lays out itself (a network plan, T-65) comes as HTML with every text escaped there. */
  const heading=s=>s.key==='fields'&&!s.unnamed?s.name:TX.auto[s.key]||s.name;
  return d.auto.map(s=>`<section data-auto="${s.key}" class="mt-6"><h2>${heading(s)} <small class="text-muted-foreground text-xs">${TX.auto.note}</small></h2>${s.intro?`<p class="text-sm text-muted-foreground">${s.intro}</p>`:''}${s.html?s.html:`<ul class="text-sm list-disc pl-5">${s.items.map(x=>`<li><a class="font-medium underline underline-offset-4" href="${x.url}">${x.n}</a>${x.note?` <small class="text-muted-foreground">${x.note}</small>`:''}</li>`).join('')}</ul>`}</section>`).join('');
}
/* A folder or collection shows its overview on top (T-29): the page of the kind overview inside it, read only, with a
   link to open it; what lies inside follows. Without one, it says how to make one. */
function overviewHtml(d){
  const ov=d.kids.find(k=>D[k]&&D[k].kind==='overview');
  if(!ov)return d.kids.length?hint(DM.noOverview):'';
  const o=D[ov];
  if(!o.blocks){if(!o.loading)loadDoc(ov).then(render);return `<section data-overview="${ov}"><p class="text-muted-foreground text-sm">${DM.loadingOverview}</p></section>`;}
  return `<section data-overview="${ov}">${o.desc?`<p class="text-muted-foreground">${o.desc}</p>`:''}${o.blocks.map(b=>b.html).join('')}<p class="text-sm"><a class="font-medium underline underline-offset-4" href="${addressOf(ov)}" data-act="open" data-id="${ov}">${DM.openOverview(o.n)}</a></p></section><hr class="my-4">`;
}
/* The view of a tab: a key of its own for a module, so the same object open in two windows keeps two states (T-142).
   It hangs on the tab itself, so it stays while windows close or move, and a split, which copies the tab, gets its own. */
const VIEWS=new WeakMap();let viewN=0;
const viewOf=t=>{if(!VIEWS.has(t))VIEWS.set(t,'v'+(++viewN));return VIEWS.get(t);};
function bodyHtml(w,i){
  if(D[w.d].t==='epd') return {h:`<div data-timeframe="${D[w.d].src}" data-win="${i}"></div>`,hs:[],to:null};
  const d=D[w.d]; let hs=d.doc?d.doc.secs.map(s=>s[0]):[],to=null;
  let h='';
  /* The contents of a page of the database are its blocks that begin with a heading (M-8), each a jump to its block. */
  if(d.blocks){h+=blocksHtml(d,w,i)+autoHtml(d);const heads=d.blocks.filter(b=>/^#{1,3} \S/.test(b.raw||''));hs=heads.map(b=>esc((b.raw||'').split('\n')[0].replace(/^#+ /,'')));to=heads.map(b=>`w${i}${b.id}`);d.levels=heads.map(b=>(b.raw||'').match(/^#+/)[0].length);}
  else if(d.doc) h+=(d.real?d.doc.intro:`<p>${d.doc.intro}</p>`)+d.doc.secs.map((s,j)=>`<h2 id="w${i}h${j}">${s[0]}</h2>${s[1]}`).join('');
  if(d.tab) h+=note(d.tab.note)+tableHtml(d.tab.head,d.tab.rows);
  if(d.t==='images'){h+=`<div class="alert"><section>${DM.imagesNote}</section></div><div class="grid grid-cols-2 gap-2 md:grid-cols-3">${TONES.map(t=>`<figure class="card aspect-video items-center justify-center text-sm" data-style="background:${t[0]};color:#fff">${t[1]}</figure>`).join('')}</div>`;}
  if(d.t==='folder'&&d.why) h+=`<p>${d.why}</p>`;
  /* An object of a kind of a module: its module draws the window (ADR-38). */
  if(window.UDModules&&UDModules.kind(d.t)) h+=`<div data-mod-body="${esc(w.d)}" data-mod-view="${viewOf(w)}">${UDModules.body(d,viewOf(w))}</div>`;
  if((d.t==='folder'||d.t==='coll')&&d.real) h+=overviewHtml(d)+(window.UDTools?UDTools.galleryHtml(d):'');
  if(d.kids.length) h+=`${d.t==='folder'||d.t==='coll'?'':`<h2>${DM.below}</h2>`}<div class="item-group" role="list" data-kids>${d.kids.filter(shown).map(k=>`<a href="#" class="item" data-variant="outline" data-size="sm" role="listitem" data-act="open" data-id="${k}"><figure>${icon(D[k].i||TYPE[D[k].t][0])}</figure><section><h4>${D[k].n}</h4><p class="text-muted-foreground text-xs">${TYPE[D[k].t][1]}</p></section></a>`).join('')}</div>`;
  if(d.html) h=d.t==='coll'?d.html+h:h+d.html;
  /* A real file shows its tags below (T-101), drawn anew with every change of them. */
  if(d.t==='file'&&d.sid&&d.canEdit!==undefined) h+=`<section data-file-tags>${tagsHtml(w.d,i,'file-')}</section>`;
  return {h,hs,to};
}
/* Lucide (ISC, licenses/Lucide-LICENSE.txt): book-open, bold, italic, strikethrough, heading, list-ordered, type. */
Object.assign(I,{book:'<path d="M12 7v14"/><path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z"/>',
  bold:'<path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8"/>',
  italic:'<path d="M19 4h-9M14 20H5M15 4 9 20"/>',
  strike:'<path d="M16 4H9a3 3 0 0 0-2.83 4"/><path d="M14 12a4 4 0 0 1 0 8H6"/><path d="M4 12h16"/>',
  heading:'<path d="M6 12h12M6 20V4M18 20V4"/>',
  olist:'<path d="M10 12h11M10 18h11M10 6h11M4 10h2M4 6h1v4"/><path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1"/>',
  text:'<path d="M12 4v16M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2M9 20h6"/>'});
Object.assign(I,{chat:'<path d="M4 5h16v11H9l-5 4z"/>',search:'<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
  /* The gear is Lucide's "settings" (ISC, licenses/Lucide-LICENSE.txt): the drawn one read as a sun (2026-11-09). */
  gear:'<path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/>',
  pin:'<path d="M9 4h6l-1 6 3 3v2H7v-2l3-3zM12 15v6"/>', more:'<path d="M5 12h.01M12 12h.01M19 12h.01"/>', x:'<path d="M6 6l12 12M18 6 6 18"/>',
  grip:'<path d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01"/>', star:'<path d="m12 3 2.8 5.8 6.2.9-4.5 4.4 1 6.3-5.5-3-5.5 3 1-6.3L3 9.7l6.2-.9z"/>',
  code:'<path d="m8 8-4 4 4 4M16 8l4 4-4 4M14 5l-4 14"/>', pulse:'<path d="M3 12h4l3-8 4 16 3-8h4"/>', flag:'<path d="M5 21V4h13l-3 4 3 4H5"/>',
  pencil:'<path d="m4 20 4-1L19 8l-3-3L5 16z"/>', back:'<path d="m15 6-6 6 6 6"/>', layout:'<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M8 4v16M3 10h5M3 15h5"/>', split:'<rect x="3" y="5" width="18" height="14" rx="1"/><path d="M12 5v14"/>',up:'<path d="m6 15 6-6 6 6"/>', down:'<path d="m6 9 6 6 6-6"/>'});
const TAGS_={net:['network'],plan:['network','main-site'],vlans:['network'],ports:['network','hardware'],tickets:['network'],hand:['on-call'],esc:['on-call'],cont:['on-call','people'],tower:['tower','main-site'],dims:['tower'],photos:['tower','main-site'],inv:['hardware'],tickets2:['hardware'],n1:['idea']};
const TAGS=TAGS_;
Object.assign(I,{check:'<rect x="4" y="4" width="16" height="16" rx="2"/><path d="m8 12 3 3 5-6"/>',board:'<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M9 4v16M15 4v16"/>',
  video:'<rect x="3" y="5" width="18" height="14" rx="1"/><path d="m10 9 5 3-5 3z"/>',slides:'<rect x="3" y="4" width="18" height="12" rx="1"/><path d="M12 16v4M8 20h8"/>',
  note:'<path d="M5 4h14v11l-5 5H5z"/><path d="M14 20v-5h5"/>',mail:'<rect x="3" y="5" width="18" height="14" rx="1"/><path d="m3 7 9 6 9-6"/>',
  net:'<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="3" y="16" width="6" height="5" rx="1"/><rect x="15" y="16" width="6" height="5" rx="1"/><path d="M12 8v4M6 16v-4h12v4"/>',send:'<path d="M21 3 3 10l7 3 3 7z"/>',cal:'<rect x="3" y="5" width="18" height="16" rx="1"/><path d="M3 10h18M8 3v4M16 3v4"/>',clock:'<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',sun:'<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4"/>',globe:'<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/>',grid:'<rect x="4" y="4" width="7" height="7"/><rect x="13" y="4" width="7" height="7"/><rect x="4" y="13" width="7" height="7"/><rect x="13" y="13" width="7" height="7"/>',lock:'<rect x="5" y="11" width="14" height="10" rx="1"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',shield:'<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6z"/><path d="m9 12 2 2 4-4"/>',opennew:'<path d="M14 4h6v6M20 4l-9 9"/><path d="M18 14v6H4V6h6"/>',quote:'<path d="M9 7H5v6h4zM19 7h-4v6h4zM9 13c0 2-1 4-3 4M19 13c0 2-1 4-3 4"/>',spark:'<path d="M12 3l2 7 7 2-7 2-2 7-2-7-7-2 7-2z"/>',ai:'<path d="M12 3l2 7 7 2-7 2-2 7-2-7-7-2 7-2z"/><path d="M19 3v4M17 5h4"/>',user:'<circle cx="12" cy="8" r="4"/><path d="M4 21c1-5 4-7 8-7s7 2 8 7"/>',plus:'<path d="M12 5v14M5 12h14"/>',eye:'<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/>'});
Object.assign(TYPE,{todo:['check',TX.types.todo],kanban:['board',TX.types.kanban],video:['video',TX.types.video],slides:['slides',TX.types.slides],notes:['note',TX.types.notes]});
const none={uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:[]};
/* i18n:mock */
const RECENT=['radio link','tower','on-call'];
/* i18n:mock */
const TITLES={board:'Tower board',walk:'Site walkthrough',deck:'Kickoff slides',quick:'Quick notes'};
/* i18n:mock */
const TONES=[['oklch(45% .06 240)','Base, north'],['oklch(50% .05 150)','Foundation'],['oklch(42% .04 40)','Segment 2'],['oklch(38% .05 280)','Crane'],['oklch(48% .03 200)','Antenna'],['oklch(36% .02 100)','Gatehouse']];
/* i18n:mock */
const CARDS=[['Mount the antenna','Update the network plan'],['Inspect the foundation','Paint the top segment'],['Order the second segment','Book the crane']];
/* i18n:mock */
const SLIDES=['Tower 50 m','Why we build','Schedule','Open questions'];
/* i18n:mock */
const QNOTES=[{h:'Call the crane company',b:'Ask for the Tuesday slot.'},{h:'',b:'Spare antenna: check the shelf in the workshop.'},{h:'Shopping',b:'Cable ties\nLabels\nGloves'},{h:'Idea',b:'Put the tower height on the start page.'},{h:'',b:'Rack photo is out of date.'}];
/* i18n:mock */
D.ttodo={t:'todo',n:'Tower tasks',kids:[],path:'not a file, lives in the database',by:'J. Roth',ch:'today',vis:'Project team, inherited',...none,
  items:[{t:'Order the second segment',done:true},{t:'Book the crane',done:true},{t:'Inspect the foundation',done:false},{t:'Mount the antenna',done:false},{t:'Update the network plan',done:false}],
  get stat(){return DM.done(this.items.filter(x=>x.done).length,this.items.length);},
  view:true,get html(){return `<div class="item-group" role="list">${this.items.map((x,k)=>todoItem(x,k,'todo')).join('')}</div>`;}};
D.tboard={t:'kanban',n:TITLES.board,w:'full',kids:[],path:DM.inDatabase,by:'J. Roth',ch:'today',vis:DM.teamInherited,...none,stat:DM.cards,
  view:true,html:`<p class="text-muted-foreground mb-3 text-sm">${DM.boardNote}</p><div class="board">${CARDS.map((x,k)=>[DM.columns[k],x]).map(c=>`<section class="card" data-size="sm" aria-label="${c[0]}"><header><h3 class="card-title">${c[0]} <small>${c[1].length}</small></h3></header><section>${c[1].map(x=>`<article class="card" data-size="sm"><section>${x}</section></article>`).join('')}</section></section>`).join('')}</div>`};
D.walk={t:'video',n:TITLES.walk,w:'wide',kids:[],path:'operations/network/walkthrough.mp4',by:'A. Keller',ch:'Oct 12',vis:DM.opsInherited,...none,stat:'12:34 · 48 MB',
  html:`<figure class="card aspect-video items-center justify-center text-muted-foreground" role="img" aria-label="${DM.player}">${icon('video').replace('<svg ','<svg class="size-24" ')}<figcaption>0:00 / 12:34</figcaption></figure><p class="text-muted-foreground text-sm">${DM.playerNote}</p>`};
D.deck={t:'slides',n:TITLES.deck,w:'wide',cur:0,kids:[],path:'projects/tower/kickoff.pptx',by:'J. Roth',ch:'Sep 30',vis:DM.teamInherited,...none,
  titles:SLIDES,
  get stat(){return DM.slide(this.cur+1,this.titles.length);},
  get html(){return `<figure class="card aspect-video items-center justify-center text-2xl font-semibold">${this.titles[this.cur]}</figure><div class="flex flex-wrap gap-2" role="group" aria-label="${DM.slides}">${this.titles.map((x,k)=>`<button type="button" class="btn" data-variant="outline" data-size="sm" data-act="slide" data-id="${k}" aria-pressed="${k===this.cur}"><b>${k+1}</b>${x}</button>`).join('')}</div><p class="text-muted-foreground text-sm">${DM.slidesNote}</p>`;}};
D.qn={t:'notes',n:TITLES.quick,w:'full',kids:[],path:DM.privateNotes,by:'you',ch:'today',vis:DM.onlyYou,...none,
  notes:QNOTES,
  get stat(){return DM.notes(this.notes.length);},
  get html(){return `<div class="flex flex-col gap-4"><input class="input mx-auto max-w-lg" type="text" data-addnote data-keep="addnote" placeholder="${TX.ed.takeNote}" aria-label="${TX.ed.takeNoteAria}"><div class="grid grid-cols-2 gap-2 md:grid-cols-3" data-notes>${this.notes.map(n=>`<article class="card" data-size="sm"><section>${n.h?`<h4 class="font-semibold">${esc(n.h)}</h4>`:''}<p class="text-sm">${esc(n.b).replace(/\n/g,'<br>')}</p></section></article>`).join('')}</div></div>`;}};
D.tower.kids=[...D.tower.kids,'ttodo','tboard','deck'];
D.net.kids=[...D.net.kids,'walk'];
C.find(c=>c.id==='me').top=['qn','n1'];
Object.assign(TAGS,{ttodo:['tower'],tboard:['tower'],deck:['tower'],walk:['network'],qn:['idea']});
/* i18n:mock */
D.plan.desc='Router, core switches and the radio link of the main site.';D.plan.cby='J. Roth';D.plan.created='Sep 12';
/* i18n:mock */
D.tower.desc='Build of the 50 m tower: status, dimensions and photos.';
/* i18n:mock */
D.hand.desc='What to do when something breaks at night.';
/* i18n:mock */
D.tower.doc.intro='This page stores the width full, so it uses all the room its window has. The navigation stays where it is.';
D.hand.toc='side';
/* i18n:mock */
D.old={t:'page',n:'Old offer notes',w:'slim',kids:[],path:'archive/old-offer.md',by:'A. Keller',ch:'Mar 04',vis:'Group ops',uses:{ext:[],int:[],data:[],vals:[],db:[]},usedIn:[],doc:P('Kept for reference.',['Result','<p>Not ordered.</p>'],['Reason','<p>Too expensive.</p>'])};
Object.entries(D).forEach(([k,d])=>{d.w=d.w||'slim';d.toc=d.toc||'marker';d.tags=TAGS[k]||[];});
const ICON={ops:'pulse',pro:'flag',me:'pencil',arc:'box'};
/* i18n:mock */
C.push({id:'arc',n:'Archive',top:['old']});
C.forEach(c=>c.i=ICON[c.id]);
/* A collection is an object like a document: it has an ID, opens in a window with its overview, and can sit inside another collection. */
TYPE.coll=['grid',TX.types.coll];TYPE.line=['grid',TX.types.line];TYPE.space=['grid',TX.types.space];
const isDeco=id=>!!D[id]&&(D[id].t==='line'||D[id].t==='space');
/* The container of an entry of nav3: its parent, or the collection it lies in at the top. */
const contOf=id=>PARENT[id]||(COLL[id]&&COLL[id].id);
/* Made-up content changes only in this browser. Objects of the database change there, and only where one may edit;
   the folder source is read only. */
const canPlace=cont=>!!D[cont]&&(D[cont].db?accOf(cont)==='edit':!D[cont].real);
const placeWhy=cont=>D[cont]&&D[cont].real&&!D[cont].db?TX.coll.folderReadOnly:ACC[accOf(cont)]||TX.coll.notHere;
function divItems(mode,id){const cont=mode==='first'?id:contOf(id),ok=canPlace(cont)?'':'disabled title="'+placeWhy(cont)+'"';
  return '<hr role="separator">'+`<button type="button" role="menuitem" data-act="line${mode}" data-id="${id}" ${ok}>${icon('hr')}${TX.coll.line(mode==='first'?TX.coll.atTop:TX.coll.below)}</button><button type="button" role="menuitem" data-act="space${mode}" data-id="${id}" ${ok}>${icon('gap')}${TX.coll.space(mode==='first'?TX.coll.atTop:TX.coll.below)}</button>`;}
function collDoc(id,n,kids,i){D[id]={t:'coll',n,i,kids,w:'wide',toc:'marker',tags:[],path:DM.collectionPath,by:'A. Keller',ch:'Oct 31',vis:DM.ops,...none,
  get stat(){return TX.coll.entries(this.kids.length);},
  /* The overview holds the settings of the collection too, for whoever may change them (the maintainer, 2026-11-09). */
  get html(){const ac=accOf(id),may=this.db?ac==='edit'||!!this.mine:!this.real&&ac==='edit',top=C.some(c=>c.id===id&&!c.alias),owner=isOwner(id);
    /* Of a source nobody is the owner: the row stays away (B-53). */
    const facts=`<dl>${this.real&&!this.db?'':`<dt>${TX.coll.owner}</dt><dd>${this.owner||'A. Keller'}</dd>`}${may?'':`<dt>${TX.coll.others}</dt><dd>${ACC[othersOf(id)].toLowerCase()}${this.acc?'':TX.coll.asDefault}</dd>`}${this.db&&!this.private?'':`<dt>${TX.coll.visibleTo}</dt><dd>${id==='me'||this.private?TX.coll.onlyYou:TX.coll.everyone}</dd>`}<dt>${TX.coll.entriesLabel}</dt><dd>${this.kids.length}</dd></dl>`;
    const set=may?`<h2>${TX.coll.settings}</h2><div class="flex max-w-sm flex-col gap-2"><label class="label" for="cname">${TX.coll.name}</label><input id="cname" class="input" data-cname="${id}" data-keep="cname:${id}" value="${this.n}" aria-label="${TX.coll.nameLabel}">
      <span class="label">${TX.coll.others}</span>${segs('cacc',(top?(this.db?[['none',TX.coll.nobody]]:[]):[['inherit',TX.coll.asAbove]]).concat([['edit',TX.coll.edit],['comment',TX.coll.comment],['read',TX.coll.read]]),this.acc||(top?(this.db?'none':'edit'):'inherit'),`data-c="${id}"`+(owner?'':` disabled title="${TX.coll.onlyOwner}"`),TX.coll.others)}
      <p class="text-muted-foreground text-sm">${TX.coll.inherited}</p></div>`:'';
    const rights=this.db?`<p>${pbtn(`data-act="rights" data-id="${id}"`,TX.coll.rights)}</p>`:'';
    /* The archive (T-34): a note that it is read only, and archiving or restoring for its owner and administrators. */
    const arch=(this.archived?`<p class="text-sm" role="status" data-archived-note><span class="badge" data-variant="secondary">${icon('box')} ${TA.archived}</span> ${TA.note}</p>`:'')
      +(this.archive?`<p>${pbtn(`data-act="${this.archived?'unarchive':'archive'}" data-id="${id}"`,this.archived?TA.restore:TA.archive)}</p>`:'');
    return facts+arch+rights+(this.archived?'':set)+(this.kids.length?'':`<p class="text-muted-foreground text-sm">${TX.coll.empty}</p>`);}};}
/* A collection in nav2 reads its name and list from its object, so moving it between nav2 and nav3 keeps one object. */
function asTop(c){Object.defineProperty(c,'n',{get(){return D[c.id].n;},set(v){D[c.id].n=v;},configurable:true,enumerable:true});Object.defineProperty(c,'top',{get(){return D[c.id].kids;},configurable:true,enumerable:true});return c;}
C.forEach(c=>{const n=c.n,top=c.top;delete c.n;delete c.top;collDoc(c.id,n,top,c.i);asTop(c);});
/* i18n:mock */
D.bud={t:'page',n:'Budget 2027',w:'slim',toc:'marker',tags:[],kids:[],path:'projects/planning-2027/budget.md',by:'J. Roth',ch:'Nov 02',vis:'Project team, inherited',...none,doc:P('First numbers for next year.',['Hardware','<p>Two switches and a spare antenna.</p>'],['Services','<p>The crane for one day.</p>'])};
/* i18n:mock */
collDoc('plan27','Planning 2027',['bud'],'grid');
/* i18n:mock */
D.plan27.desc='Ideas and numbers for next year. A collection inside Projects.';
C.find(c=>c.id==='pro').top.push('plan27');
/* Collections inside a collection below Projects, to try showing one in nav2 (2026-11-09). */
/* i18n:mock */
collDoc('bud27','Budget lines',[],'grid');D.plan27.kids.push('bud27');collDoc('q127','Quarter 1',[],'grid');D.bud27.kids.push('q127');
D.plan27.i='grid';
/* i18n:mock */
D.ops.desc='Network, site logs and the on-call handbook.';D.arc.acc='read';D.hand.acc='comment';
TYPE.coll[0]='grid';
/* i18n:mock */
D.pro.desc='Builds and purchases.';
const PARENT={},COLL={};
/* A collection inside another can be shown in nav2 as well (the maintainer, 2026-11-09). That entry only points at it: the
   collection lies where it lies, the tree takes no notice of the entry, and the entry goes when the collection stops
   being one, or comes to stand in nav2 itself. */
const aliasOf=id=>C.some(c=>c.alias&&c.id===id);
function asAlias(id){return {id,alias:true,get n(){return D[id].n;},get top(){return D[id].kids;},get i(){return D[id].i||'grid';}};}
function pruneAliases(){for(let i=C.length-1;i>=0;i--){const c=C[i];if(c.alias&&(!D[c.id]||D[c.id].t!=='coll'||C.some(x=>!x.alias&&x.id===c.id)))C.splice(i,1);}}
function rebuildPlaces(){for(const k in PARENT)delete PARENT[k];for(const k in COLL)delete COLL[k];pruneAliases();
  C.forEach(c=>{if(c.alias)return;const walk=(id,p)=>{PARENT[id]=p;COLL[id]=c;D[id].kids.forEach(k=>walk(k,id));};c.top.forEach(id=>walk(id,null));});}
rebuildPlaces();
/* The places above a document of the workspace, from its collection down, as keys; null where its place is only text
   (a file, a page of the folder source) or it has none. */
const crumbIds=id=>{const d=D[id];if(!d||!d.real)return null;const a=[];for(let x=PARENT[id];x;x=PARENT[x])a.unshift(x);
  const c=COLL[id];if(c&&c.id!==id&&D[c.id])a.unshift(c.id);return a.length&&a.every(x=>D[x])?a:null;};
const placeOf=id=>{if(D[id].place)return D[id].place;if(C.some(c=>c.id===id))return TX.tree.workspace;const a=[];for(let x=PARENT[id];x;x=PARENT[x])a.unshift(D[x].n);return (COLL[id]?[COLL[id].n,...a]:a).join(' › ');};
/* Where a document lies, as Copy path puts it on the clipboard: the path of its file, and for an object of the database
   the places above it and its name, which the tree already holds, so a tab not loaded yet is not fetched for it (B-62). */
function copyPath(id){
  const d=D[id],path=unesc(!d.db&&d.path?d.path:[placeOf(id),d.n].filter(Boolean).join(' › '));
  (navigator.clipboard?navigator.clipboard.writeText(path):Promise.reject()).then(()=>toast(TX.make.pathCopied(path)),()=>toast(`${TX.msg.noClipboard} ${path}`));
}
const esc=s=>String(s).replace(/[&<>"]/g,m=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[m]));
const unesc=s=>String(s).replace(/&(amp|lt|gt|quot);/g,(m,k)=>({amp:'&',lt:'<',gt:'>',quot:'"'}[k]));
const plain=h=>{const e=document.createElement('div');e.innerHTML=h;return e.textContent;};
/* The phone form of C22's workspace starts below 48rem: nav2 and nav3 open over the window. */
const phone=()=>matchMedia('(width < 48rem)').matches;
const W3=300;
const newTab=(d,general=false)=>({d,general,top:0,fly:false,gear:false,cmt:false,find:false,q:'',cur:0,src:false});
const S={help:false,user:{name:'',login:'',email:'',groups:[],initials:'?',admin:false},view:'workspace',prev:'workspace',sec:{favorites:'all',recent:'all',files:'share',resources:'values',rights:'groups',mail:'inbox',bookmarks:'bar',news:'all',profile:'acct',todo:'mine',cal:'all',time:'week',vac:'y26',notes:'quick'},landing:false,cq:'',addIn:null,just:null,prof:false,filters:false,newN:0,
  focus:0,rail:!phone(),limit:8,tog:{},tryW:{},treeTop:0,s1:0,s2:3,w3:W3,theme:'system',scale:100,first:false,clock:false,
  ctx:null,newAt:null,tmenu:null,hist:null,tlist:null,toast:'',aid:false,chat:[],into:'qn',tpls:[],
  favs:[],open:{ops:true,pro:true},pin:{ops:true},so:{todo:{mine:true},cal:{all:true},time:{week:true},vac:{y26:true},notes:{quick:true}},spin:{},mods:{mail:true,private:true,bookmarks:true,news:true,ai:true,network:true,lists:true,video:true,slides:true,notes:true},menu:null,
  sq:'',strat:'full',ai:false,ftype:'',ftags:[],
  wins:[{tabs:[newTab('plan',true)],a:0,hist:['plan']}]};
const at=i=>S.wins[i].tabs[S.wins[i].a]||null;
/* What others may do: edit, comment or only read. Set on a collection, folder or document, and inherited by what is below it. */
const ACC=TX.acc;
const contAcc=id=>PARENT[id]?accOf(PARENT[id]):COLL[id]?accOf(COLL[id].id):'edit';
/* What others may do: the level set on an object or above it (shown as a lock and in the settings). What the viewer may
   do comes from the server as its role (ADR-29) and decides what is greyed out; the demo has no roles and uses the level. */
const othersOf=id=>{for(let x=id;x;x=PARENT[x])if(D[x]&&D[x].acc)return D[x].acc;const c=COLL[id];return c&&D[c.id].acc||(D[id]&&D[id].db?'none':'edit');};
const RANK={read:1,comment:2,edit:3,manage:4,owner:5};
const accOf=id=>{const r=D[id]&&D[id].db&&D[id].role;if(!r)return othersOf(id);return RANK[r]>=3?'edit':r==='comment'?'comment':'read';};
const kidsOpen=id=>{const v=S.tog[id];return v!==undefined?v:id.startsWith('dir:')?false:D[id].kids.length<=S.limit;};
/* Moments come from the server in UTC (RFC 3339) and show in the time zone of this device (2026-11-09); what is no
   moment, such as "today" or made-up dates, shows as it is. */
const when=(v,time=true)=>{const t=/^\d{4}-\d\d-\d\dT/.test(v||'')?new Date(v):null;if(!t||isNaN(t))return esc(v||'');
  return t.toLocaleString(UDI18n.locale,{month:'short',day:'2-digit',...(time?{hour:'2-digit',minute:'2-digit',hourCycle:'h23'}:{})}).replace(',','');};
/* "<when> by <who>" only where who is known: '—' stands for an author the server does not name (B-46). */
const authored=(F,when,who)=>who&&who!=='—'&&who!=='–'?F.by(when,who):when;
const chg=d=>String(d.ch).includes(' by ')?d.ch:authored(TX.facts,d.ch,d.by);
/* Tags in the head of a window: square chips of the pack (C22 a.badge). */
const tagBadges=(tags,act)=>tags.map(t=>`<a href="#" class="badge" data-variant="outline" data-act="${act}" data-tag="${t}" title="${TX.tree.tagged(t)}">#${t}</a>`).join('');

/* A row of a list in nav3 is C22's tree row (li > div): the toggle first (a button while it has children, else an empty
   place), then the name. The document open in the active window carries aria-current and the word "open"; what was just
   made, and what is selected, aria-selected. A line or a space between entries is a row of its own. */
const toggleHtml=(id,label,kids,open)=>kids?`<button type="button" data-toggle data-act="tog" data-id="${id}" aria-expanded="${open}" aria-label="${TX.tree.toggle(label)}">${icon('chev')}</button>`:'<span data-toggle aria-hidden="true"></span>';
/* A line or a space is C22's row holding only an hr (a space: hr[data-variant=space]); data-deco names its kind for the
   script and the tests, without a look of its own. */
const decoInner=t=>t==='line'?'<hr>':'<hr data-variant="space">';
/* A closed entry with children says how many wait inside (variant A of T-5): closed by the rule, its title names the
   rule; closed by the reader, only the number. */
const waitsInside=(id,open)=>{const n=D[id].kids.filter(shown).length;if(open||!n)return '';
  const rule=S.tog[id]===undefined;return `<small data-inside title="${TX.tree.inside(n)}${rule?TX.tree.stayClosed(S.limit):''}">${n}</small>`;};
function rowHtml(id){
  if(!shown(id))return '';
  const sl=isSel('n3',id)||S.just===id?' aria-selected="true"':'';
  if(isDeco(id))return `<li><div data-deco="${D[id].t}" data-row="${id}"${sl} title="${TX.tree.decoRemove(D[id].n)}">${decoInner(D[id].t)}</div></li>`;
  const d=D[id],open=kidsOpen(id),t=at(S.focus),cur=t&&t.d===id;
  return `<li><div data-row="${id}"${sl}>${toggleHtml(id,d.n,d.kids.length>0,open)}${S.ren===id?`${icon(d.i||TYPE[d.t][0])}<input class="input" data-size="sm" data-ren="${id}" value="${d.n}" aria-label="${TX.tree.name}">`
    :`<button type="button" data-act="open" data-id="${id}" title="${d.n}"${cur?' aria-current="page"':''}>${icon(d.i||TYPE[d.t][0])}<span>${d.n}</span></button>${S.phSort?UDPhone.arrows(id):waitsInside(id,open)||(cur?`<small>${TX.tree.open}</small>`:'')}`}</div>
    ${d.kids.length&&open?`<ul>${d.kids.map(rowHtml).join('')}</ul>`:''}</li>`;
}
const ADDTYPES=['page','folder','bookmark','table','todo','kanban','notes','excel','slides','video','images','view','db','ipnet','devices'];
/* The first build: switched-off modules disappear, but what is not built yet stays in sight, greyed out. */
const LATER={view:['files','resources','bookmarks','news','mail','todo','cal','time','vac','notes'],add:ADDTYPES.filter(k=>!['page','folder'].includes(k)),prof:['notif','src','store'],tool:['split','opencol','newwin','aid','qn']};
/* A view a module on brings is built, whatever the mockup had under that name (News, Bookmarks): modView, below. */
const later=(kind,id)=>!(kind==='view'&&modView(id))&&(S.first&&LATER[kind].includes(id)&&!(kind==='prof'&&id==='src'&&window.UDSources&&UDSources.on())||notBuilt(kind,id));
/* What the real app does not have yet is greyed out, never made up (T-106): views and kinds of the mockup only show their
   content under /dev/ui. */
const NOTBUILT={view:['bookmarks','news','mail','todo','cal','notes'],add:ADDTYPES.filter(k=>!['page','folder'].includes(k))};
const notBuilt=(kind,id)=>!!S.real&&!!NOTBUILT[kind]&&NOTBUILT[kind].includes(id);
/* Why a document cannot be edited, for the greyed pencil: nothing that is not built or not allowed simply goes missing. */
/* Whether a tab shows its document for editing: what was chosen for this document, else the setting "open for editing". */
/* Pages and folders are made in collections of the database only; elsewhere New says why, instead of making a page that
   cannot be written (2026-11-09). */
const madeHere=id=>{const d=D[id];if(!d||d.db||id==='qn')return '';return d.real?TX.tree.readOnlySource:TX.tree.demoContent;};
const editing=t=>!!(t&&(t.editOf===t.d?t.edit:S.openEdit));
const setEdit=(t,v)=>{t.edit=!!v;t.editOf=t.d;};
const noEdit=id=>{const d=D[id];return d.blocks?TX.tree.noEdit(accOf(id)==='comment'?TX.tree.commentOn:TX.tree.read)
  :d.real?TX.tree.fromSource:TX.tree.madeUp;};
const off=(kind,id)=>later(kind,id)?' disabled data-later="1"':'';
/* In the real app a module that is on brings its kind itself (New › Modules), never the made-up one beside it (B-61). */
const addTypes=()=>ADDTYPES.filter(k=>(!MODTYPE[k]||S.mods[MODTYPE[k]])&&!(S.real&&k==='bookmark'));
function treeHtml(){
  /* On a phone each collection is a screen of its own (T-105): nav3 shows the one picked in nav2. */
  const one=phone()&&S.phc&&C.find(c=>c.id===S.phc&&!isDeco(c.id)),open=one?[one]:openColls();
  if(!open.length) return `<p class="text-muted-foreground text-xs">${TX.tree.noneOpen}</p>`;
  /* One section per open collection: its head on the pack's band, the lock when others may not edit, New at the end. */
  return open.map(c=>`<section${D[c.id].demo?' data-demo':''}><header data-cdrop="${c.id}" data-ctx="coll" data-ctxid="${c.id}"><a href="#" data-act="open" data-id="${c.id}" title="${TX.tree.openColl(c.n)}"><span>${c.n}</span>${othersOf(c.id)!=='edit'?`${icon('lock').replace('<svg ',`<svg data-lock aria-label="${ACC[othersOf(c.id)]}" `).replace(' aria-hidden="true"','')}`:''}</a>${D[c.id].demo?demoBadge():''}${canPlace(c.id)?newBtn(`data-act="addmenu" data-id="${c.id}" aria-expanded="${S.addIn===c.id}" aria-label="${TX.tree.newIn(c.n)}" title="${TX.tree.newIn(c.n)}"`):''}</header>
    <ul class="workspace-tree">${c.top.map(rowHtml).join('')}</ul></section>`).join('')+autoHint();
}
/* Under the stacked collections: the rule of opening by itself, which the reader sets under Settings. */
const autoHint=()=>`<p class="text-muted-foreground text-xs" data-auto-hint>${icon('info').replace('<svg ','<svg class="size-3.5 inline-block" ')} ${TX.tree.autoHint(S.limit)}</p>`;
/* New at the head of nav2 or of a collection: C22's small outline button with the word and the plus. */
const newBtn=attrs=>`<button type="button" class="btn" data-variant="outline" data-size="xs" ${attrs}><span>${TX.tree.newLabel}</span>${icon('plus')}</button>`;
/* New, in nav2 and in the head of a collection: one menu in groups, and typing filters it (the command menu of C22).
   It floats over everything below its button, so nothing moves. */
Object.assign(I,{link:'<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',hr:'<path d="M4 12h16"/>',gap:'<path d="M4 5h16M4 19h16M12 9v6"/>'});
const SOON=` disabled data-later="1" title="${TX.tree.comesLater}"`;
/* New in a collection: what is needed most comes first, a page, then tables, databases, single records, and boards and
   lists (the maintainer, 2026-11-09); within a block the same order of need. Right after the page come the templates a
   page can start from (M-8). */
const NEWGROUPS=[['',['page']],[TX.add.groups.tables,['table','excel']],[TX.add.groups.databases,['db','view']],[TX.add.groups.records,['ipnet','devices','bookmark']],[TX.add.groups.boards,['kanban','todo','notes']],[TX.add.groups.media,['images','slides','video']],[TX.add.groups.organize,['folder']]];
function addPop(){
  if(!S.addIn)return '';
  const n2=S.addIn==='n2',c=!n2&&D[S.addIn];if(!n2&&!c)return '';
  /* An entry with a description (a template) is C22's div > span + small after the icon. */
  const it=(act,id,label,ico,extra='',desc='')=>`<button type="button" role="menuitem" data-act="${act}" data-id="${id}" data-filter="${label}" ${extra}>${icon(ico)}${desc?`<div><span>${label}</span><small>${esc(desc)}</small></div>`:label}</button>`;
  const grp=(h,items)=>`<div role="group">${h?`<span role="heading">${h}</span>`:''}${items}</div>`;
  const place=n2?'':canPlace(S.addIn)?'':' disabled title="'+placeWhy(S.addIn)+'"';
  const groups=n2?[grp(TX.add.make,it('newcoll','',TX.add.collection,'grid')),grp(TX.add.setApart,it('n2line','',TX.add.line,'hr')+it('n2space','',TX.add.space,'gap')),grp(TX.add.bringIn,it('none','',TX.add.import,'down',SOON)+it('none','',TX.add.link,'link',SOON))]
    :[...NEWGROUPS.flatMap(([h,ks],k)=>[k===1&&c.db&&S.tpls.length?grp(TX.add.fromTemplate,S.tpls.map(x=>it('addtpl',x.id,x.n,'page',`data-c="${S.addIn}"`+(madeHere(S.addIn)?` disabled title="${madeHere(S.addIn)}"`:''),x.desc||x.place)).join('')):'',(()=>{const items=ks.filter(k=>addTypes().includes(k)).map(k=>[TYPE[k][1],it('add',k,TYPE[k][1],TYPE[k][0],`data-c="${S.addIn}"`+(off('add',k)||(madeHere(S.addIn)?` disabled title="${madeHere(S.addIn)}"`:'')))]);
        if(h===TX.add.groups.organize)items.push([TX.add.collection,it('newcoll',S.addIn,TX.add.collection,'grid')]);
        return items.length?grp(h,items.map(x=>x[1]).join('')):'';})()]).filter(Boolean),
      /* The kinds of the modules on (ADR-38), only in a collection of the database. */
      c.db&&window.UDModules&&UDModules.kinds().some(k=>k.stored)?grp(TX.add.modules,UDModules.kinds().filter(k=>k.stored).map(k=>it('addmod',esc(k.id),esc(k.name),k.icon,`data-c="${S.addIn}"`+(madeHere(S.addIn)?` disabled title="${madeHere(S.addIn)}"`:''))).join('')):'',
      grp(TX.add.setApart,it('lineend',S.addIn,TX.add.line,'hr',place)+it('spaceend',S.addIn,TX.add.space,'gap',place)),
      grp(TX.add.bringIn,it('none','',TX.add.import,'down',SOON)+it('none','',TX.add.link,'link',SOON)+(S.mods.bookmarks&&!S.real?it('open','bm:import',TX.add.importBookmarks,'down',off('add','bookmark')):''))];
  /* C22's command menu, fixed below the head it belongs to (data-style, kept inside the window after a render). */
  return `<div class="command fixed z-50 w-64 border shadow-md" data-menu="new" data-style="left:${S.addAt.x}px;top:${S.addAt.y}px" aria-label="${n2?TX.add.newInNav2:TX.add.newInColl(c.n)}"><header>${icon('search')}<input data-nfilter value="${esc(S.addQ)}" placeholder="${TX.add.typeToFilter}" aria-label="${TX.add.filter}" autocomplete="off" spellcheck="false" role="combobox" aria-expanded="true"></header><div role="menu" class="scrollbar-sm" data-empty="${TX.add.nothing}">${groups.join('<hr role="separator">')}</div></div>`;
}
/* Typing filters the entries of a command menu by name and keywords; arrows move the choice, Enter takes it. The focus
   stays in the field. keep is the entry chosen before a redraw (its data-to). */
function filterCommand(menu,q,keep){
  const items=[...menu.querySelectorAll('[role="menuitem"]')],w=q.trim().toLowerCase();
  items.forEach(n=>{n.classList.remove('active');n.setAttribute('aria-hidden',String(!!w&&!(n.dataset.filter+' '+(n.dataset.keywords||'')).toLowerCase().includes(w)));});
  const shown=items.filter(n=>n.getAttribute('aria-hidden')!=='true'&&!n.disabled),first=(keep&&shown.find(n=>n.dataset.to===keep))||(w&&shown[0]);if(first)first.classList.add('active');
}
function stepCommand(menu,dir){
  const items=[...menu.querySelectorAll('[role="menuitem"]')].filter(n=>n.getAttribute('aria-hidden')!=='true'&&!n.disabled);if(!items.length)return;
  const k=items.findIndex(n=>n.classList.contains('active'));items.forEach(n=>n.classList.remove('active'));
  const n=items[(k<0?(dir>0?0:items.length-1):k+dir+items.length)%items.length];n.classList.add('active');n.scrollIntoView({block:'nearest'});
  return n;
}
/* A new collection gets the first free number, and its name is written in place. */
function freeName(base){const used=new Set(Object.values(D).filter(d=>d.t==='coll'||d.t==='folder').map(d=>plain(d.n)));let n=1;while(used.has(`${base} (${n})`))n++;return `${base} (${n})`;}
/* Every entry of a menu carries its icon (2026-11-09). */
Object.assign(I,{trash:'<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',copy:'<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>',
  sort:'<path d="M7 4v16M4 17l3 3 3-3M14 6h6M14 12h4M14 18h2"/>',win:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18"/>'});
const CTXI={copen:'eye',cpin:'pin',collhead:'x',open:'eye',addmenu2:'plus',newcoll:'grid',n2line:'hr',n2space:'gap',linefirst:'hr',lineafter:'hr',lineend:'hr',spacefirst:'gap',spaceafter:'gap',spaceend:'gap',
  fav:'star',favopen:'eye',favdel:'star',favfile:'star',fopen:'eye',cgear:'gear',opengear:'gear',decodel:'trash',opentab:'layout',opencol:'split',addchild:'plus',copylink:'link',sec:'eye',secclose:'x',secup:'up',secdown:'down',none:'pencil',view:'eye',
  selopen:'layout',selpin:'pin',selclear:'x',dupl:'copy',copyto:'copy',sortaz:'sort',sortza:'sort',close:'x',closeothers:'x',closeright:'x',closeleft:'x',closeall:'x',keep:'pin',dup:'copy',copypath:'link',
  newwin:'split',move:'split',closewin:'x',aid:'ai',split:'split',delobj:'trash',trash:'trash',export:'down',importtable:'excel',importzip:'folder',pdf:'down',problems:'info'};
const mi=act=>icon(CTXI[act]||'more');
/* A right click opens the menu of what is under it, everywhere: tab, collection, list entry, section, view. */
/* Duplicate, where one may add next to it, and sort the children of anything that holds two or more. */
/* Turn a collection into a folder or back. A collection at the top, and the private notes, stay collections. */
/* Show a collection that lies inside another in nav2 too, or no longer. */
function showItem(id){
  if(!D[id]||D[id].t!=='coll'||C.some(c=>!c.alias&&c.id===id))return '';
  return aliasOf(id)?`<button type="button" role="menuitem" data-act="unshow" data-id="${id}">${icon('x')}${TX.item.removeFromNav2}</button>`:`<button type="button" role="menuitem" data-act="show" data-id="${id}">${icon('pin')}${TX.item.showInNav2}</button>`;
}
function kindItem(id){
  const d=D[id];if(d.t!=='coll'&&d.t!=='folder')return '';if(d.real&&!d.db)return '';
  if(d.t==='coll'&&(C.some(c=>c.id===id&&!c.alias)||d.private))return '';
  const may=d.db?accOf(id)==='edit':true,to=d.t==='coll'?'folder':'collection';
  return `<button type="button" role="menuitem" data-act="tokind" data-id="${id}" data-k="${to}"${may?'':' disabled'}>${icon(to==='folder'?'folder':'grid')}${TX.item.turnInto(TX.item[to])}</button>`;
}
/* Delete sits last, after a line, and asks in place: the first click turns it into the question, the second deletes
   (no confirm(), as in C22). What lies in the database goes into the trash with everything below it; made-up content
   goes here and now. Whoever may change it may delete it, a collection at the top only its owner, and private notes stay. */
function delItem(id){
  const d=D[id];if(!d||isDeco(id))return '';
  const top=C.some(c=>c.id===id&&!c.alias),ask=!!(S.ctx&&S.ctx.ask);
  const why=d.real&&!d.db?TX.item.sourceReadOnly:d.private||id==='me'?TX.item.privateStays:!d.db?'':top&&!d.mine?TX.item.onlyOwner:!d.mine&&accOf(id)!=='edit'?ACC[accOf(id)]:'';
  const u=ask&&S.ctx.uses,used=u&&(u.usedIn.length||u.hidden)?`<p class="text-muted-foreground w-60 px-2 py-1 text-xs whitespace-normal" data-uses="${id}">${TX.item.embeddedIn([...u.usedIn,...(u.hidden?[TX.item.hiddenPages(u.hidden)]:[])].join(', '))}</p>`:'';
  return `<hr role="separator"><button type="button" role="menuitem" data-variant="destructive" data-act="delobj" data-id="${id}" aria-pressed="${ask}"${why?` disabled title="${why}"`:''}>${mi('delobj')}${ask?TX.item.deleteYes:TX.item.del}</button>${used}`;
}
/* Before deleting, the question names where the object, or anything below it, is embedded (M-28). */
async function loadUses(id){
  const d=D[id];if(!d||!d.db)return;
  try{const r=await fetch('/api/objects/'+encodeURIComponent(d.sid)+'/uses',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    const a=await r.json();if(S.ctx&&S.ctx.ask&&S.ctx.id===id){S.ctx.uses={usedIn:a.usedIn.map(esc),hidden:a.hidden|0};render();}}
  catch(e){}
}
/* Export as files: a zip of the collection as normal files, what the viewer sees (docs/export.md). */
/* Only what the server writes as files: not the objects of modules (ADR-38). The server decides who reads what. */
function exportItem(id){return D[id]&&D[id].db&&['coll','collection','folder','page'].includes(D[id].t)?`<button type="button" role="menuitem" data-act="export" data-id="${id}">${mi('export')}${TX.item.exportFiles}</button><button type="button" role="menuitem" data-act="exportmd" data-id="${id}">${mi('export')}${TX.item.exportMarkdown}</button>`:'';}
/* Data exchange (ADR-37, exchange.js): a foreign table becomes a page below, where one may create; a page saves as PDF
   only when the server prints (the Office module), otherwise the browser prints. */
function exchangeItems(id){
  const d=D[id];if(!d||!d.db||!window.UDExchange)return '';
  const may=accOf(id)==='edit';
  return `<button type="button" role="menuitem" data-act="importtable" data-id="${id}"${may?'':` disabled title="${ACC[accOf(id)]}"`}>${mi('importtable')}${TX.item.importTable}</button>`+
    `<button type="button" role="menuitem" data-act="importzip" data-id="${id}"${may?'':` disabled title="${ACC[accOf(id)]}"`}>${mi('importzip')}${TX.item.importZip}</button>`+
    (S.pdf&&d.t==='page'?`<button type="button" role="menuitem" data-act="pdf" data-id="${id}">${mi('pdf')}${TX.item.pdf}</button>`:'')+
    /* A folder or collection with its pages as one PDF, in the order of the tree (T-209). */
    (S.pdf&&['coll','collection','folder'].includes(d.t)?`<button type="button" role="menuitem" data-act="folderpdf" data-id="${id}">${mi('pdf')}${TX.item.folderPdf}</button>`:'');
}
function dupSort(id){
  const cont=contOf(id),may=cont?canPlace(cont):(D[id].db?S.canCreate:!D[id].real),kids=D[id].kids.filter(x=>!isDeco(x)).length,sorts=kids>1&&(D[id].db?accOf(id)==='edit':!D[id].real);
  /* Copy to (T-214): what the server copies, for pages, folders and collections; a private one only duplicates. */
  const copies=S.real&&D[id].db&&D[id].sid&&!D[id].private&&COPYTYPES.includes(D[id].t);
  return `<hr role="separator"><button type="button" role="menuitem" data-act="dupl" data-id="${id}"${may?'':' disabled'}>${mi('dupl')}${TX.item.duplicate}</button>`+(copies?`<button type="button" role="menuitem" data-act="copyto" data-id="${id}">${mi('copyto')}${TX.item.copyTo}</button>`:'')+(sorts?`<button type="button" role="menuitem" data-act="sortaz" data-id="${id}">${mi('sortaz')}${TX.item.sortAZ}</button><button type="button" role="menuitem" data-act="sortza" data-id="${id}">${mi('sortza')}${TX.item.sortZA}</button>`:'');
}
/* Where "Copy to…" may put an entry (T-214): every collection, folder and page of the database the viewer may change, in
   the order of the tree, but never the entry itself or what lies below it. The server decides again. */
const COPYTYPES=['coll','folder','page'];
function copyTargets(id){
  const out=[],seen=new Set();
  const walk=x=>{const d=D[x];if(!d||x===id||isDeco(x)||seen.has(x))return;seen.add(x);
    if(d.real&&d.db&&d.sid&&!d.gone&&COPYTYPES.includes(d.t)&&canPlace(x))out.push(x);(d.kids||[]).forEach(walk);};
  C.filter(c=>!c.arch&&!c.alias&&!isDeco(c.id)).forEach(c=>walk(c.id));
  /* A collection that lies in something may go to the top again; one at the top is duplicated there. */
  if(D[id].t==='coll'&&contOf(id)&&S.canSpaces)out.unshift('');
  return out;
}
/* The choice of the place is C22's .command where the menu was: a search over the places, each with its path as the
   second line. Names and paths are escaped already. */
function copyPop(){
  const p=S.copy;if(!p||!D[p.id])return '';
  const T=TX.item,items=copyTargets(p.id).map(k=>{const name=k?D[k].n:TX.tree.workspace,place=k?placeOf(k):'';
    return `<button type="button" role="menuitem" class="text-start" data-act="copygo" data-id="${p.id}" data-to="${k}" data-filter="${name}" data-keywords="${place}">${icon(k?TYPE[D[k].t][0]:'grid')}<div><span>${name}</span><small>${place}</small></div></button>`;}).join('');
  return `<div class="command fixed z-50 w-72 border shadow-md" data-menu="copyto" data-style="left:${p.x}px;top:${p.y}px" aria-label="${T.copyTo}"><header>${icon('search')}<input data-cfilter value="${esc(p.q)}" placeholder="${T.searchPlace}" aria-label="${T.searchPlace}" autocomplete="off" spellcheck="false" role="combobox" aria-expanded="true"></header><div role="menu" class="scrollbar-sm" data-empty="${T.noTarget}"><div role="group" aria-labelledby="copy-h"><span role="heading" id="copy-h">${T.copyOf(D[p.id].n)}</span>${items}</div></div></div>`;
}
/* The copy goes to the end of its new place, as a drop with Ctrl does. */
async function copyInto(id,to){
  if(!D[id]||to&&!D[to])return;
  const tops=C.filter(c=>D[c.id]&&D[c.id].db&&!c.alias&&!c.arch),kids=to?D[to].kids:tops.map(c=>c.id);
  if(await copyTo([id],to,kids[kids.length-1]||''))toast(TX.msg.copiedTo(plain(to?D[to].n:TX.tree.workspace)));
}
function ctxHtml(){
  const c=S.ctx;if(!c)return '';
  if(c.kind.startsWith('ph'))return UDPhone.sheet(c);
  const B=(act,label,id=c.id,extra='')=>`<button type="button" role="menuitem" data-act="${act}" data-id="${id}" ${extra}>${mi(act)}${label}</button>`;let items='',title='';
  const K=TX.ctx;
  /* The star of the entry (T-219), where it may carry one. */
  const star=key=>{const sid=S.favs&&starId(key);return sid?B('fav',isFav(sid)?TX.fav.remove:TX.fav.add,key):'';};
  if(c.kind==='fav'){const f=(S.favs||[]).find(x=>x.id===c.id);if(!f)return '';title=favTitle(f);items=B('favopen',K.open)+B('favdel',TX.fav.remove);}
  if(c.kind==='frow'){title=c.label;items=B('fopen',K.open)+B(isFav(c.id)?'favdel':'favfile',isFav(c.id)?TX.fav.remove:TX.fav.add,c.id,`data-name="${c.label}"`);}
  if(c.kind==='coll'){title=D[c.id].n;items=B('copen',K.copen)+B('cpin',S.pin[c.id]?K.keepStop:K.keep,c.id,`title="${K.alsoDouble}"`)+(S.open[c.id]?B('collhead',K.close):'')+B('open',K.overview)+star(c.id)+'<hr role="separator">'+B('addmenu2',K.newInIt)+B('newcoll',K.newColl)+(c.n3?divItems('first',c.id):'<hr role="separator">'+B('n2line',K.lineBelow)+B('n2space',K.spaceBelow))+showItem(c.id)+dupSort(c.id)+exportItem(c.id)+exchangeItems(c.id)+kindItem(c.id)+'<hr role="separator">'+B('cgear',K.settingsName)+delItem(c.id);}
  if(c.kind==='deco'){title=D[c.id].n;items=B('decodel',K.remove);}
  if(c.kind==='win'){const w=S.wins[0],older=olderOf(w);title=K.window;items=tabMenuHtml(0,w.a)+(older.length?'<hr role="separator">'+older.map(x=>`<button type="button" role="menuitem" data-act="open" data-id="${x}">${icon(TYPE[D[x].t][0])}${D[x].n}</button>`).join(''):'')+(S.mods.ai?'<hr role="separator">'+B('aid',K.ai,'',off('tool','aid')):'');}
  if(c.kind==='sel'&&S.sel){const z=S.sel.z;title=K.selected(S.sel.ids.length);items=(z==='n3'?B('selopen',K.openTabs):z==='n2'?B('selopen',K.openNav3)+B('selpin',K.keepThem):'')+'<hr role="separator">'+B('selclear',K.clearSel);}
  if(c.kind==='row'){const d=D[c.id];title=d.n;items=B('open',K.open)+B('opentab',K.ownTab)+(S.wins.length<4&&!phone()?B('opencol',K.newColumn,c.id,off('tool','opencol')):'')+(phone()?UDPhone.rowItems(c.id):'')+star(c.id)+'<hr role="separator">'+(COLL[c.id]?B('addchild',K.newBelow,c.id,madeHere(c.id)?'disabled title="'+madeHere(c.id)+'"':accOf(c.id)==='edit'?'':'disabled title="'+ACC[accOf(c.id)]+'"'):'')+divItems('after',c.id)+B('copylink',K.copyLink)+showItem(c.id)+dupSort(c.id)+exportItem(c.id)+exchangeItems(c.id)+kindItem(c.id)+B('opengear',K.settingsMeta)+delItem(c.id);}
  if(c.kind==='row'&&isDeco(c.id)){title=D[c.id].n;items=B('decodel',K.remove,c.id,canPlace(contOf(c.id))?'':'disabled title="'+placeWhy(contOf(c.id))+'"');}
  if(c.kind==='sec'){title=c.label;items=B('sec',K.open)+(S.so[S.view]&&S.so[S.view][c.id]?B('secclose',K.close):'')+(c.sort?B('secup',K.moveUp)+B('secdown',K.moveDown):'')+'<hr role="separator">'+B('none',K.rename,'',`disabled title="${K.withEditing}"`);}
  if(c.kind==='free'){title=K.newLabel;items=c.acts.map(x=>{if(x[0]==='-')return '<hr role="separator">';const [act,id]=x[0].split(':');return B(act,x[1],id||'');}).join('');}
  if(c.kind==='view'){title=c.label;items=B('view',K.open)+(S.view===c.id&&S.rail?B('view',K.hideNav):'');}
  return ctxMenu(title,`<div role="heading">${title}</div>${items}`,c.x,c.y);
}
/* A menu that opens where the pointer or its button is: C22's context menu, its panel fixed at that place (data-style,
   moved inside the window after a render). It hangs inside the workspace like every menu of it. */
const ctxMenu=(label,inner,x,y,attrs='')=>`<div class="context-menu"${attrs}><div data-cm-panel role="menu" aria-label="${esc(plain(label))}" class="max-h-full"${phone()?'':` data-style="left:${x}px;top:${y}px"`}>${inner}</div></div>`;
/* An entry of nav1 or nav2 (C22 .workspace-item): what is shown or open carries aria-current; what is not built yet stays
   in sight, greyed out (aria-disabled). */
/* Kept open is data-pinned: the pack draws its line at the start thicker than that of an entry only open for now (a
   shape, not a colour), so the entry needs no pin of its own. A pinned section of a view keeps its pin. */
const pinMark=()=>icon('pin').replace('<svg ','<svg data-pin ');
/* A made-up collection says so beside its name, as C22's .badge; the entry carries data-demo and C22 frames it. */
const demoBadge=()=>`<span class="badge" data-variant="outline">${TX.tree.demoBadge}</span>`;
function navItem(act,id,label,ico,on,extra='',no=false,title='',tail=''){const l=no||(act==='view'&&later('view',id))||(act==='sec'&&S.view==='profile'&&later('prof',id));return `<button type="button" class="workspace-item" data-act="${act}" data-id="${id}"${on?' aria-current="page"':''} title="${title||label}${l?TX.nav.notBuilt:''}" ${extra}${l?' disabled aria-disabled="true" data-later="1"':''}>${icon(ico)}<span>${label}</span>${tail}</button>`;}
const navLabel=(ico,label,title='')=>`<span class="workspace-label"${title?` title="${title}"`:''}>${icon(ico)}<span>${label}</span></span>`;
/* Favorites (T-219): the account's own marks, by the ID of the object. The server keeps them and names only what may be
   read now; without the database there are none (S.favs is null). The mockup keeps them for the visit, by its own keys. */
const OBJECT_ID=/^[0-9a-hjkmnp-tv-z]{10}$/;
const starId=key=>{const d=D[key];if(!d||d.gone||d.t==='line'||d.t==='space')return null;
  if(!S.real)return key.includes(':')?null:key;
  return d.sid&&OBJECT_ID.test(d.sid)&&(d.db||d.t==='file')?d.sid:null;};
const favKey=f=>S.real?SID[f.id]:f.id;
const isFav=sid=>(S.favs||[]).some(f=>f.id===sid);
const favList=()=>(S.favs||[]).filter(f=>{const d=D[favKey(f)];return !d||!d.gone;});
/* The name as it stands now, where the workspace has the object; else as the server told it. */
const favTitle=f=>{const d=D[favKey(f)];return d&&d.n&&d.n!=='…'?d.n:esc(f.title);};
const favIco=f=>{const t=f.kind==='collection'?'coll':f.kind;return TYPE[t]?TYPE[t][0]:'page';};
const favMeta=key=>{const d=D[key];return {title:unesc(d.n),kind:d.t==='coll'?'collection':d.t,area:d.t==='file'?'files':'docs'};};
async function loadFavs(){
  try{const r=await fetch('/api/favorites',{credentials:'same-origin',headers:{Accept:'application/json'}});if(r.ok){S.favs=await r.json();render();}}catch(e){}
}
function toggleFav(sid,meta){
  if(!S.favs||!sid)return;
  const had=isFav(sid);
  if(!had&&!meta)return;
  S.favs=had?S.favs.filter(f=>f.id!==sid):[...S.favs,{id:sid,...meta}];
  if(!S.real)return;
  fetch('/api/favorites/'+encodeURIComponent(sid),{...same,method:had?'DELETE':'PUT'}).then(async r=>{if(!r.ok){const a=await r.json().catch(()=>({}));throw new Error(UDI18n.said(a.error)||TX.fav.failed);}})
    .catch(e=>{toast(e.message||TX.fav.failed);loadFavs();});
}
/* A favorite opens like any entry; one the tree does not hold opens by its address. */
function openFavorite(sid){
  const f=[...(S.favs||[]),...((S.viewed&&S.viewed.entries)||[])].find(x=>x.id===sid);if(!f)return;
  const key=favKey(f);
  if(f.kind==='file'){openFile(sid);return;}
  if(key&&D[key]){openDoc(key);return;}
  if(f.area==='files'){S.view='files';S.rail=true;S.sec.files=sid;return;}
  location.href='/o/'+encodeURIComponent(sid);
}
const favEntry=f=>navItem('favopen',f.id,favTitle(f),favIco(f),false,`data-ctx="fav" data-ctxid="${f.id}"`,false,favTitle(f));
/* Recently viewed (T-220): the account keeps what its person opened, never what was loaded, moved, shown in a panel or
   drawn again after a reload. The object goes in the body, not the address, which the log of requests keeps. A switched
   off list is the server's business: it keeps nothing. */
function noteSid(sid){
  if(!S.real||!S.favs||S.recents==='off'||!sid||!OBJECT_ID.test(sid))return;
  fetch('/api/recent',{...same,method:'POST',body:JSON.stringify({id:sid})}).then(r=>{if(r.ok&&S.view==='recent')loadViewed();}).catch(()=>{});
}
const noteView=id=>{if(id&&addressed(id))noteSid(starId(id));};
async function loadViewed(){
  /* Drawn anew only where the list or the switch is in sight: a late answer must not move what another section shows. */
  try{const r=await fetch('/api/recent',{credentials:'same-origin',headers:{Accept:'application/json'}});if(r.ok){S.viewed=await r.json();if(S.view==='recent'||S.view==='profile'&&S.sec.profile==='acct')render();}}catch(e){}
}
const viewedNow=()=>{if(S.viewed===undefined){S.viewed=null;loadViewed();}return S.viewed;};
async function changeViewed(method,body){
  try{const r=await fetch('/api/recent',{...same,method,body:body&&JSON.stringify(body)});if(!r.ok)throw new Error();}
  catch(e){toast(TX.viewed.failed);}
  loadViewed();
}
function viewedNav3(){
  if(S.recents==='off')return `<div id="tree">${colLabel(TX.viewed.title)}${hint(TX.viewed.instanceOff)}</div>`;
  const R=viewedNow();if(!R)return '<div id="tree"></div>';
  const rows=R.entries.filter(f=>{const d=D[favKey(f)];return !d||!d.gone;});
  return `<div id="tree">${colLabel(TX.viewed.title)}${rows.length?`<ul class="workspace-tree">${rows.map(f=>`<li><div><span data-toggle aria-hidden="true"></span><button type="button" data-act="recentopen" data-id="${f.id}" title="${favTitle(f)}">${icon(favIco(f))}<span>${favTitle(f)}</span></button></div></li>`).join('')}</ul><div>${pbtn('data-act="recentclear"',TX.viewed.clear)}</div>`:hint(R.off?TX.viewed.off:TX.viewed.empty)}</div>`;
}
const viewedProfile=()=>{if(!S.real||!S.favs)return '';
  if(S.recents==='off')return panel(`${ptitle(TX.viewed.title)}${hint(TX.viewed.instanceOff)}`,' data-viewed');
  const R=viewedNow();if(!R)return '';
  return panel(`${ptitle(TX.viewed.title)}<label class="label"><input class="input" type="checkbox" role="switch" data-viewed-switch${R.off?'':' checked'}> ${R.off&&S.recents==='optin'?TX.viewed.turnOn:TX.viewed.keep}</label>${hint(TX.viewed.hint)}<div>${pbtn('data-act="recentclear"',TX.viewed.clear)}</div>`,' data-viewed');};
/* What nav3 shows: the open collections of nav2, in its order, those shown there from inside others among them. */
const openColls=()=>C.filter(c=>!isDeco(c.id)&&S.open[c.id]);
function nav2Html(){
  const s=phone()?1:S.s2;
  if(S.view==='workspace'){
    /* Every collection is in nav2, so an open one is always in sight: favorites on top, the others below. A right click has the rest. */
    /* Open for now or kept open: kept open draws the line on the left. Lines and spaces set groups apart; all of it is
       sorted by dragging, and the account keeps the order (the browser a copy). */
    const sl=c=>isSel('n2',c.id)?' aria-selected="true"':'';
    const row=c=>isDeco(c.id)?`<div data-deco="${D[c.id].t}" data-favid="${c.id}"${sl(c)} data-ctx="deco" data-ctxid="${c.id}" title="${TX.nav.decoRemove(D[c.id].n)}">${decoInner(D[c.id].t)}</div>`
      :S.ren===c.id?`<div class="workspace-item">${icon(c.i||'grid')}<input class="input" data-size="sm" data-ren="${c.id}" value="${D[c.id].n}" aria-label="${TX.nav.collName}"></div>`
      :navItem('coll',c.id,c.n,c.i||D[c.id].i||'grid',!!S.open[c.id],`data-ctx="coll" data-ctxid="${c.id}" data-favid="${c.id}"${sl(c)}${c.alias?' data-alias="1" data-ref':''}${S.pin[c.id]?' data-pinned="1"':''}${D[c.id].demo?' data-demo':''}`,false,c.alias?TX.nav.liesIn(placeOf(c.id)):'',D[c.id].demo?demoBadge():'');
    /* The archive (T-34): hidden until asked for, then below the others, each marked archived. */
    const arch=S.real?`<hr><button type="button" class="btn" data-variant="ghost" data-size="xs" data-act="showarch" aria-pressed="${!!S.showArch}" data-archive-toggle>${icon('box')}<span>${S.showArch?TA.hide:TA.show}</span></button>${S.showArch?`<div data-archive-list>${ARCH.length?ARCH.map(id=>navItem('coll',id,D[id].n,'box',!!S.open[id],`data-ctx="coll" data-ctxid="${id}" data-archived="1"`,false,TA.readOnly)).join(''):`<p class="text-muted-foreground text-xs">${TA.none}</p>`}</div>`:''}`:'';
    const favs=favList(),favBlock=favs.length?`<div data-favorites>${navLabel('star',TX.fav.title)}${favs.map(favEntry).join('')}</div><hr>`:'';
    return `<header><span>${TX.nav.collections}</span>${newBtn(`data-act="addmenu" data-id="n2" aria-expanded="${S.addIn==='n2'}" aria-label="${TX.nav.newInNav2}" title="${TX.nav.newThing}"`)}</header>${favBlock}<div id="clist">${C.filter(c=>!c.arch).map(row).join('')}</div>${arch}`;
  }
  if(S.view==='search') return '<div>'+[['exact',TX.nav.exact,'quote'],['full',TX.nav.full,'search'],['meaning',TX.nav.meaning,'spark']].map(x=>navItem('strat',x[0],x[1],x[2],S.strat===x[0])).join('')+(S.mods.ai?'<hr>'+navItem('ai','ai',TX.nav.askAI,'ai',S.ai):'')+'</div>';
  if(S.view==='profile') return '<div>'+PROFSET.map(x=>navItem('sec',x[0],x[1],x[2],S.sec.profile===x[0])).join('')+'<hr>'+navLabel('shield',TX.nav.admin)+PROFADM.map(x=>navItem('sec',x[0],x[1],x[2],S.sec.profile===x[0])).join('')+'</div>';
  /* Lists that belong to the user can be sorted by dragging. Entries that act, such as import, sit apart below them. */
  const mv=modView(S.view),all=(mv?modSections:SECTIONS[S.view]||modSections)(),srt=!mv&&!!SORT[S.view],items=all.filter(x=>!x[3]),acts=all.filter(x=>x[3]);
  const so=S.so[S.view],sp=S.spin[S.view]||{};
  const one=x=>navItem('sec',x[0],x[1],x[2],so&&!x[3]?!!so[x[0]]:S.sec[S.view]===x[0],(srt&&!x[3]&&!x[4]?`data-secid="${x[0]}"${isSel('sec',x[0])?' aria-selected="true"':''}`:'')+(sp[x[0]]&&!x[3]?' data-pinned="1"':''));
  return '<div>'+items.map(one).join('')+(acts.length?'<hr>'+acts.map(one).join(''):'')+'</div>';
}
const SECTIONS={
  favorites:()=>[['all',TX.fav.all,'star']],
  recent:()=>[['all',TX.viewed.all,'clock']],
  files:()=>FS.pending?[]:FS.on?[...FS.roots.map(r=>[r.id,esc(r.n),r.archived?'box':r.role==='user'?'user':r.role==='tenant'?'hd':'grid']),['newfcoll',TX.nav.newColl,'plus',1],['ext',TX.nav.addSource,'plus',1],['farch',S.showArch?TA.hide:TA.show,'box',1]]
    :[['home',TX.nav.myFiles,'user'],['share',TX.nav.share,'hd'],['ext',TX.nav.addSource,'plus',1]],
  todo:()=>[...TL.map(l=>[l.id,l.n,l.i]),['newlist',TX.nav.newList,'plus',1]],
  cal:()=>[['all',TX.nav.allCals,'grid',0,1],...CALS.map(c=>[c.id,c.n,c.i]),['import',TX.nav.importCal,'down',1]],
  time:()=>timeReal('time')?[['tt',TX.nav.timeTracking,'clock']]:[['week',TX.nav.thisWeek,'clock'],['last',TX.nav.lastWeek,'clock'],['oct',TX.nav.october,'cal'],['export',TX.nav.export,'down',1]],
  vac:()=>timeReal('vac')?[['tl',TX.nav.leave,'sun']]:[['y26','2026','sun'],['y27','2027','sun'],['plan',TX.nav.planVacation,'plus',1]],
  notes:()=>[...BOARDS.map(b=>[b.id,b.n,b.i]),['newboard',TX.nav.newBoard,'plus',1]],
  /* The real app lists only what is built (T-106); the made-up groups stay for /dev/ui. */
  resources:()=>{const gs=resGroups(),g=resGroup(gs);if(g)S.sec.resources=g.id;return gs.map(x=>[x.id,x.n,x.i]);},
  /* The tab Rights (ADR-29) is drawn by rights.js. */
  rights:()=>window.UDRights?UDRights.SECTIONS:[],
  mail:()=>[['inbox',TX.nav.inbox,'mail'],['sent',TX.nav.sent,'send'],['archive',TX.nav.archive,'box']],
  bookmarks:()=>[...BM.map(f=>[f.id,f.n,f.i]),['import',TX.nav.import,'down',1]],
  news:()=>[...FEEDS.map(f=>[f.id,f.n,f.i]),['sub',TX.nav.subscribe,'plus',1]],
};
const docText=d=>[d.n,d.tags.join(' '),d.doc?d.doc.intro:'',d.doc?d.doc.secs.map(s=>s[0]+' '+plain(s[1])).join(' '):'',d.tab?d.tab.rows.flat().join(' '):'',d.html?plain(d.html):''].join(' ');
function hits(){
  const q=S.sq.trim();
  if(!q&&!S.ftags.length&&!S.ftype) return null;
  return Object.keys(D).filter(id=>{const d=D[id];if(id.includes(':')||d.gone)return false;
    if(S.ftype&&d.t!==S.ftype) return false;
    if(!S.ftags.every(t=>d.tags.includes(t))) return false;
    if(!q) return true;
    return S.strat==='exact'?docText(d).includes(q):docText(d).toLowerCase().includes(q.toLowerCase());});
}
/* The full-text search of the server finds pages that are not loaded yet; its hits come first. */
const hitsWithServer=()=>{const local=hits();const q=S.sq.trim();if(local===null||!q||S.apiQ!==q||!S.apiHits)return local;
  const real=S.apiHits.map(h=>SID[h.id]).filter(id=>D[id]&&!local.includes(id)&&(!S.ftype||D[id].t===S.ftype));return [...real,...local];};
let searchTimer=null;
function searchServer(){if(udSearch.real()){udSearch.results();return;}clearTimeout(searchTimer);const q=S.sq.trim();if(!q)return;searchTimer=setTimeout(async()=>{
  try{const r=await fetch('/api/search?q='+encodeURIComponent(q),{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)return;
    const hs=await r.json();if(S.sq.trim()!==q)return;S.apiQ=q;S.apiHits=hs;S.apiSnip={};hs.forEach(h=>{if(SID[h.id])S.apiSnip[SID[h.id]]=h.snippet;});refreshHits();}catch(e){}},180);}
function snippet(d,q){const t=docText(d),i=t.toLowerCase().indexOf(q.toLowerCase());if(!q||i<0)return '';const a=Math.max(0,i-28);return (a?'… ':'')+esc(t.slice(a,i))+'<mark>'+esc(t.slice(i,i+q.length))+'</mark>'+esc(t.slice(i+q.length,i+q.length+46))+' …';}
/* A hit of a search is C22's entry: its icon, the title, the place, the excerpt with the matches marked (data-snip). In a
   list of hits they stand in an .item-group. */
const hitItem=(attrs,ico,title,place,snip)=>`<a href="#" class="item" data-size="sm" role="listitem" ${attrs}><figure>${icon(ico)}</figure><section><h4>${title}</h4>${place?`<p>${place}</p>`:''}${snip?`<p data-snip>${snip}</p>`:''}</section></a>`;
const hitList=items=>`<div class="item-group" role="list">${items}</div>`;
/* A tag to filter by: a small outline button, pressed while it filters. */
const tagToggle=(attrs,t,on)=>`<button type="button" class="btn" data-variant="outline" data-size="xs" ${attrs} aria-pressed="${!!on}">#${t}</button>`;
function resultsHtml(){
  if(udSearch.real())return udSearch.resultsHtml();
  const h=hitsWithServer(),q=S.sq.trim();
  const allTags=[...new Set(Object.values(D).flatMap(d=>d.tags))].sort();
  if(h===null) return `${colLabel(TX.search.recent)}<ul class="workspace-tree">${RECENT.map(x=>`<li><div><span data-toggle aria-hidden="true"></span><button type="button" data-act="recent" data-id="${x}" title="${x}">${icon('search')}<span>${x}</span></button></div></li>`).join('')}</ul>
    <hr>${colLabel(TX.search.tags)}<div class="flex flex-wrap gap-1">${allTags.map(t=>`<a href="#" class="badge" data-variant="outline" data-act="ftag" data-tag="${t}">#${t}</a>`).join('')}</div>`;
  const answer=S.ai&&q&&h.length?`<div class="alert" data-answer><h2>${TX.search.mockAnswerTitle}</h2><section>${TX.search.mockAnswer(h.slice(0,2).map(x=>D[x].n).join(', '))}</section></div>`:'';
  const note=S.strat==='meaning'?hint(TX.search.mockMeaning):'';
  return `${answer}${colLabel(TX.search.hits(h.length))}${note}${h.length?hitList(h.map(x=>hitItem(`data-act="open" data-id="${x}"`,TYPE[D[x].t][0],D[x].n,placeOf(x),q?((S.apiSnip&&S.apiQ===q&&S.apiSnip[x])||snippet(D[x],q)):'')).join('')):hint(TX.search.nothing)}`;
}
/* nav3 of the search: Filter as a small button, its choices below it, then the results. */
function searchHtml(){
  if(udSearch.real())return udSearch.pageHtml();
  const allTags=[...new Set(Object.values(D).flatMap(d=>d.tags))].sort(),n=S.ftags.length+(S.ftype?1:0);
  return `<div class="flex flex-col gap-2"><div>${pbtn(`data-act="filters" aria-expanded="${S.filters}"`,TX.search.filter(n),'view')}</div>
    ${S.filters?`<div class="flex flex-col gap-2" data-filters><select class="select" data-size="sm" id="stype" aria-label="${TX.search.type}"><option value="">${TX.search.allTypes}</option>${Object.keys(TYPE).filter(k=>!['dir','res','mail'].includes(k)).map(k=>`<option value="${k}"${S.ftype===k?' selected':''}>${TYPE[k][1]}</option>`).join('')}</select><div class="flex flex-wrap gap-1">${allTags.map(t=>tagToggle(`data-act="ftag" data-tag="${t}"`,t,S.ftags.includes(t))).join('')}</div></div>`:''}
    <div id="sres" class="flex flex-col gap-2">${resultsHtml()}</div></div>`;
}
function sourceOf(d){
  if(d.blocks)return ['---',`title: ${d.n}`,'---',''].concat(...d.blocks.map(b=>[...b.raw.split('\n'),'']));
  const front=['---',`title: ${d.n}`,`width: ${d.w}`,`contents: ${d.toc}`,`tags: [${d.tags.join(', ')}]`,'---',''];
  const body=[d.doc.intro,''];
  d.doc.secs.forEach(s=>body.push('## '+s[0],'',plain(s[1]),''));
  return front.concat(body);
}
/* The text outside of comments: from <!-- to the next --> nothing is seen, and one left open takes the rest. */
function outsideComments(md){
  let out='',from=0;
  for(;;){
    const open=md.indexOf('<!--',from);
    if(open<0)return out+md.slice(from);
    out+=md.slice(from,open);
    const end=md.indexOf('-->',open+4);
    if(end<0)return out;
    from=end+3;
  }
}
/* The words of Markdown as one sees them (B-72): no front matter, no markers, no syntax; its lines are those with
   something to see, so reading and writing count the same. */
function seenLines(md){
  return outsideComments(md).split('\n').map(l=>/^\s*(```|~~~|::)/.test(l)||/^\s*\|?[\s:|-]*-[\s:|-]*$/.test(l)?'':
    l.replace(/^\s*(?:(?:#{1,6}|[-*+]|\d+[.)]|>)\s+)+/,'').replace(/^\[[ xX]\]\s+/,'').replace(/!\[[^\]]*\]\([^)]*\)/g,'')
      .replace(/\[([^\]]*)\]\([^)]*\)/g,'$1').replace(/\[\[([^\]]*)\]\]/g,'$1').replace(/\*\*|__|~~|`|(^|\s)[*_](?=\S)|(\S)[*_](?=\s|$)/g,'$1$2')
      .replace(/\|/g,' ').replace(/\s+/g,' ').trim()).filter(Boolean);
}
function statusHtml(d){
  let left;
  if(d.doc){const e=Object.values(EDS).find(x=>D[x.key]===d);
    const lines=e?seenLines(e.ed.text()):d.blocks?seenLines(d.blocks.map(b=>b.raw).join('\n\n'))
      :[plain(d.doc.intro),...d.doc.secs.flatMap(s=>[s[0],plain(s[1])])].join('\n').split('\n').map(l=>l.trim()).filter(Boolean);
    const txt=lines.join('\n'),w=(txt.match(/\S+/g)||[]).length;
    /* On a phone the status line keeps to one row (C22's window there is narrow): the words and the format. */
    left=`<span>${TX.status.words(w)}</span>`+(phone()?'':`<span>${TX.status.characters(txt.length)}</span><span>${TX.status.lines(lines.length)}</span><span>${TX.status.minRead(Math.max(1,Math.ceil(w/200)))}</span>`);}
  else if(d.tab) left=`<span>${TX.status.rows(d.tab.rows.length)}</span><span>${TX.status.columns(d.tab.head.length)}</span>`;
  else if(d.t==='images') left=`<span>${TX.status.images}</span>`;
  else if(d.html) left=`<span>${d.stat||''}</span>`;
  else left=`<span>${TX.status.children(d.kids.length)}</span>`;
  return `<footer aria-label="${TX.status.label}">${left}<span data-fill></span><span>${d.doc?'Markdown · UTF-8':TYPE[d.t][1]}</span></footer>`;
}
const EMBED_KINDS=TX.embedKinds;
/* The facts in the drawer: C22's drawer lists, a dl of names and values each; where something is used, a plain list. */
const factList=(pairs,attrs='')=>pairs.length?`<dl${attrs}>${pairs.map(([k,v])=>`<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl>`:'';
/* A collection or folder of the database has no content to load: its facts come when the details show them (B-53,
   B-54), and again each time it is opened or its rights change. */
async function loadFacts(d){
  /* d.facts is the asking that counts, then 'done': an answer that is late after a newer asking is dropped. */
  const asked=d.facts={};
  Object.assign(d,{ch:'',created:'',vis:''});
  let a=null;
  try{
    /* Not /api/doc: that one is an opening and goes into the log of access (B-55). */
    const r=await fetch('/api/objects/'+encodeURIComponent(d.sid)+'/facts',{credentials:'same-origin',headers:{Accept:'application/json'}});
    if(r.ok)a=await r.json();
  }catch(e){}
  if(d.facts!==asked)return;
  if(a)Object.assign(d,{ch:when(a.ch),created:a.created?when(a.created,false):'',vis:(a.seenBy||[]).map(esc).join(', '),path:esc(a.path||'')});
  d.facts='done';render();
}
const ownFacts=d=>d.real&&d.db&&(d.t==='coll'||d.t==='folder');
window.UDFactsChanged=()=>{for(const d of Object.values(D))if(ownFacts(d))delete d.facts;render();};
function factsHtml(d){
  if(ownFacts(d)&&!d.facts)loadFacts(d);
  const busy=d.loading||(ownFacts(d)&&d.facts!=='done');
  const inWs=placeOf(Object.keys(D).find(k=>D[k]===d));
  const u=d.uses||{},rows=(k,l)=>(u[k]||[]).map(x=>[l,x]);
  /* What is embedded stands in a list of its own, headed by its kind: block, part, section or value. */
  const F=TX.facts,uses=[...rows('ext',F.external),...rows('int',F.internal),...rows('data',F.data),...rows('db',F.database)],embeds=[...rows('vals',F.value),...(u.emb||[]).map(e=>[e.l,e.x])];
  /* While the page is on its way (a large register takes a while) the facts that come with it show as C22's skeleton,
     so nobody takes the panel for the whole answer (B-51). */
  const waiting=busy?`<div class="flex flex-col gap-2" data-facts-loading><span class="sr-only">${TX.ed.loading}</span><div class="skeleton h-4 w-1/2" aria-hidden="true"></div><div class="skeleton h-4 w-full" aria-hidden="true"></div><div class="skeleton h-4 w-2/3" aria-hidden="true"></div></div>`:'';
  return `<div class="flex flex-col gap-2" data-facts${busy?' aria-busy="true"':''}><h3>${F.metadata}</h3><dl><dt>${F.name}</dt><dd>${d.n}</dd><dt>${F.type}</dt><dd>${TYPE[d.t][1]}</dd>
    ${d.desc?`<dt>${F.description}</dt><dd>${d.desc}</dd>`:''}${inWs?`<dt>${F.inWorkspace}</dt><dd>${inWs}</dd>`:''}${busy||!d.path?'':`<dt>${F.onDisk}</dt><dd>${d.path}</dd>`}
    ${d.created?`<dt>${F.created}</dt><dd>${authored(F,d.created,d.cby||d.by)}</dd>`:''}${d.ch?`<dt>${F.changed}</dt><dd>${chg(d)}</dd>`:''}${d.db&&d.owner?`<dt>${F.owner}</dt><dd>${d.owner}</dd>`:''}${busy||!d.vis?'':`<dt>${F.visibleTo}</dt><dd data-seen-by>${d.vis}</dd>`}${d.share?`<dt>${F.onShare}</dt><dd><code data-share-path>${esc(d.share.path)}</code>${(d.share.open_by||[]).length?`<br><small data-open-by>${F.openSamba(esc(d.share.open_by.join(', ')))}</small>`:''}</dd>`:''}</dl>${attachmentsHtml(d)}${waiting}
    ${d.t!=='folder'&&!d.html?`<h3>${F.uses}</h3>${factList(uses)}${factList(embeds,' data-kinds')}${uses.length||embeds.length?'':hint(F.nothingYet)}
    <h3>${F.usedIn}</h3>${(d.usedIn||[]).length?`<ul class="text-sm">${d.usedIn.map(x=>`<li>${x}</li>`).join('')}</ul>`:hint(F.noOther)}
    ${d.blocks?`<h3>${F.versions}</h3>${versionsHtml(d)}`:''}`:''}</div>`;
}
/* The drawer of a window (C22's aside[data-drawer]): its head with an icon, the name and a close button, then its parts. */
const drawer=(label,head,inner,act,i)=>`<aside data-drawer aria-label="${label}"><header>${head}<button type="button" class="btn" data-variant="ghost" data-size="icon-sm" data-act="${act}" data-w="${i}" aria-label="${TX.facts.closeDrawer(label)}">${icon('x')}</button></header>${inner}</aside>`;
/* The comments of a made-up document: what they belong to as the drawer's heading, the comments as C22's timeline, other
   commented elements as entries. */
function cmtHtml(t,i){
  if(D[t.d].blocks)return dbCmtHtml(t,i);
  const d=D[t.d],cs=d.comments||[],sel=t.cb,g={};cs.forEach(c=>(g[c.b]=g[c.b]||[]).push(c));
  const row=c=>`<li><header><b>${esc(c.who)}</b><time>${esc(c.when)}</time></header><p>${esc(c.t)}</p></li>`;
  const here=sel?`<h3 data-cfor><span>${esc(t.cbl||sel)}</span> <small>#${esc(sel)}</small></h3>${(g[sel]||[]).length?`<ol class="timeline" data-size="sm">${g[sel].map(row).join('')}</ol>`:hint(TX.cmt.none)}
    <div class="input-group"><input class="input" data-addcmt="${i}" data-keep="addcmt:${i}" placeholder="${TX.cmt.writeHint}" aria-label="${TX.cmt.write}"></div>`
    :hint(TX.cmt.belongs);
  const rest=Object.keys(g).filter(k=>k!==sel).map(k=>cmtGo(i,k,g[k][0].l,String(g[k].length))).join('');
  return drawer(TX.cmt.title,`${icon('chat')}${TX.cmt.title}`,`${here}${rest?`<h3>${sel?TX.cmt.elsewhere:TX.cmt.onPage}</h3><div class="item-group" role="list">${rest}</div>`:''}`,'cmt',i);
}
/* An element of the page with comments, to go to them: C22's entry with the count at its end. */
const cmtGo=(i,id,label,side)=>`<a href="#" class="item" data-size="sm" role="listitem" data-act="cblk" data-w="${i}" data-id="${esc(id)}" data-l="${esc(label)}"><figure>${icon('quote')}</figure><section><h4>${esc(label)}</h4></section><aside><small>${side}</small></aside></a>`;
/* The width a reader tries (variant A of T-5): whoever may not change a page tries another width here, until the page
   is loaded anew, and the drawer says what is stored; whoever may change it stores it for everyone. */
const widthOf=id=>S.tryW[id]||D[id].w;
const tried=id=>S.tryW[id]&&S.tryW[id]!==D[id].w?`<p><span class="badge" data-variant="secondary" data-tried>${TX.gear.trying(TX.gear.widths[S.tryW[id]],TX.gear.widths[D[id].w])}</span></p>`:'';
function gearHtml(t,i,hasSecs){
  const G=TX.gear,opts=o=>Object.entries(o),d=D[t.d],no=d.db&&!mayTag(t.d)?` disabled title="${G.onlyChange}"`:'',seg=(act,list,cur,label)=>segs(act,list,cur,`data-w="${i}"`+(act==='setacc'?(isOwner(t.d)?'':` disabled title="${G.onlyOwner}"`):no),label);
  return drawer(G.title,G.title,`<h3>${G.view}</h3>
    ${hasSecs?prow(G.contents,seg('settoc',opts(G.tocs),d.toc,G.contents)):''}
    ${prow(G.width,segs('setw',opts(G.widths),widthOf(t.d),`data-w="${i}"`,G.width))}${tried(t.d)}
    ${prow(G.pageView,pbtn(`disabled title="${G.comesLater}"`,G.dinLater))}
    ${d.db&&d.blocks?prow(G.template,seg('settpl',opts(G.templates),d.tpl?'offered':'off',G.template)):''}
    <h3>${G.others}</h3>${prow(d.acc?G.setHere:G.inherited(ACC[othersOf(t.d)].toLowerCase()),seg('setacc',opts(G.accs),d.acc||'inherit',G.others))}
    ${hint(d.db?G.keptDb:G.keptDemo)}
    ${d.db?prow(G.peopleLinks,pbtn(`data-act="rights" data-id="${t.d}"`,G.rights)):''}
    ${d.db&&d.blocks?prow(G.passwordsIn,pbtn(`data-act="secrets" data-id="${t.d}"`,G.passwords)):''}
    ${window.UDKinds?UDKinds.kindRow(t.d,d,mayTag(t.d)):''}
    ${tagsHtml(t.d,i)}
    ${descHtml(t.d,i)}
    ${window.UDFields?UDFields.editor(t.d,d,mayTag(t.d)):''}
    ${factsHtml(d)}${window.UDModules?UDModules.facts(d):''}`,'gear',i);
}
/* Tags of an object of the database are kept in it: whoever may change it adds them here and takes them off with the x of
   a tag (M-28). Pages of the folder source take theirs from the front matter; the demo keeps its own until reload. */
const keptTags=d=>d.db||(d.t==='file'&&!!d.sid);
const mayTag=id=>{const d=D[id];return keptTags(d)&&(d.canEdit!==undefined?d.canEdit:d.mine||accOf(id)==='edit');};
function tagsHtml(id,i,at=''){
  /* Each tag is C22's outline badge that searches for it; the x beside it takes it off. */
  const d=D[id],may=mayTag(id),chips=d.tags.map(t=>tagBadges([t],'tagsearch')+(may?`<button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-act="tagdel" data-w="${i}" data-tag="${t}" aria-label="${TX.tags.remove(t)}" title="${TX.tags.remove(t)}">${icon('x')}</button>`:'')).join('');
  const add=may||!keptTags(d)&&!d.real?`<input class="input" data-size="sm" data-addtag="${i}" data-keep="addtag-${at}${i}-${esc(id)}" placeholder="${TX.tags.addHint}" aria-label="${TX.tags.add}" maxlength="40">`
    :keptTags(d)?hint(TX.tags.onlyChange):hint(TX.tags.fromFile);
  return `<h3>${TX.tags.title}</h3><div class="flex flex-wrap items-center gap-1" data-tags>${chips||`<span class="text-muted-foreground text-xs">${TX.tags.none}</span>`}</div>${add}`;
}
/* The description of an object of the database (T-37): one line of at most 120 characters, what agents read in lists and
   people on top of the page; whoever may change the object sets it here, Enter keeps it, empty takes it away. */
function descHtml(id,i){
  const d=D[id];if(!d.db)return '';
  if(!mayTag(id))return '';
  return `<h3>${TX.desc.title}</h3><input class="input" data-size="sm" data-desc="${i}" data-keep="desc:${i}:${id}" value="${d.desc||''}" placeholder="${TX.desc.hint}" aria-label="${TX.desc.title}" maxlength="120">`;
}
/* Writes of the same thing of the same object go one after the other, so the server keeps what was chosen last
   (B-75): a later one is not sent while an earlier one is on its way. A page that is left or loaded again cannot wait:
   the newest waiting one of each is sent at once and outlives the page (B-76; keepalive takes 64 KB in all, far more
   than these bodies need). */
const writing={},waiting=new Set();
function inTurn(key,url,options){
  const w={key,url,options};waiting.add(w);
  const run=(writing[key]||Promise.resolve()).then(()=>{if(w.left)return w.left.then(r=>r.clone());waiting.delete(w);return fetch(url,{...same,...options});});
  writing[key]=run.catch(()=>{});return run;
}
addEventListener('pagehide',()=>{
  const newest=new Map();for(const w of waiting)newest.set(w.key,w);
  const sent=new Map([...newest].map(([key,w])=>[key,fetch(w.url,{...same,...w.options,keepalive:true})]));
  /* A page kept by the browser and shown again goes on with its queue: what was sent here is not sent once more. */
  for(const w of waiting)w.left=sent.get(w.key);
  waiting.clear();
});
async function saveDescription(id,v){
  const d=D[id];
  try{const r=await inTurn('desc:'+id,'/api/objects/'+encodeURIComponent(d.sid)+'/description',{method:'PUT',body:JSON.stringify({description:v})});
    if(r.status===400){toast(TX.desc.oneLine);return;}
    if(!r.ok)throw new Error(String(r.status));
    d.desc=esc((await r.json()).description);toast(d.desc?TX.desc.kept:TX.desc.removed);render();}
  catch(e){toast(e.message==='403'?TX.desc.onlyChange:TX.desc.failed);}
}
/* Width and contents of a document of the database are kept with it (ADR-16, M-8); made-up content keeps them until
   reload. If the server refuses, the view goes back. */
async function saveView(id,key,field,value){
  const d=D[id],before=d[key];d[key]=value;render();
  if(!d.db)return;
  try{const r=await inTurn(field+':'+id,'/api/objects/'+encodeURIComponent(d.sid)+'/view',{method:'PUT',body:JSON.stringify({[field]:value})});if(!r.ok)throw new Error(String(r.status));}
  catch(e){if(d[key]===value){d[key]=before;render();}toast(e.message==='403'?TX.desc.viewOnly:TX.desc.viewFailed);}
}
/* Templates (M-8): UnderDoc's own and the pages offered as one, for New. A page is offered from its gear. */
async function loadTemplates(){
  try{const r=await fetch('/api/templates',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    /* UnderDoc's own say their name and what they are for in the chosen language; a page offered as a template is as written. */
    const own=(x,s)=>x.id.startsWith('builtin:')?UDI18n.said(s):s;
    S.tpls=(await r.json()).map(x=>({id:esc(x.id),n:esc(own(x,x.n)),desc:esc(own(x,x.desc||'')),place:esc(x.place||'')}));render();}
  catch(e){S.tpls=[];}
}
async function saveTemplate(id,on){
  const d=D[id],before=!!d.tpl;d.tpl=on;render();
  try{const r=await inTurn('tpl:'+id,'/api/objects/'+encodeURIComponent(d.sid)+'/template',{method:'PUT',body:JSON.stringify({template:on})});if(!r.ok)throw new Error(String(r.status));loadTemplates();}
  catch(e){if(d.tpl===on){d.tpl=before;render();}toast(e.message==='403'?TX.desc.templateOnly:TX.desc.templateFailed);}
}
/* The list goes whole, so the next change starts from this one: it shows at once and goes back if the server refuses. */
async function saveTags(id,tags){
  const d=D[id],before=d.tags,mine=tags.map(esc);d.tags=mine;
  const to=d.t==='file'?'/api/files/':'/api/objects/';
  const back=()=>{if(d.tags===mine){d.tags=before;render();}};
  try{const r=await inTurn('tags:'+id,to+encodeURIComponent(d.sid)+'/tags',{method:'PUT',body:JSON.stringify({tags})});
    if(r.status===400){back();toast(TX.tags.badTag);return false;}
    if(!r.ok)throw new Error(String(r.status));
    const kept=(await r.json()).tags.map(esc);if(d.tags===mine){d.tags=kept;render();}return true;}
  catch(e){back();toast(e.message==='403'?TX.tags.onlyChange:TX.tags.saveFailed);return false;}
}
function tabHtml(x,k,i){
  const on=k===S.wins[i].a;
  /* The general tab only shows while it holds a document. Older ones lie below it as a stack, and its arrow lists them. */
  if(x.general){if(!x.d)return '';const d=D[x.d],w=S.wins[i],older=olderOf(w).length;
    return `<div class="workspace-tab" data-general${older?' data-stack':''} data-dw="${i}" data-dt="${k}" title="${TX.tab.general}"><button type="button" role="tab" aria-selected="${on}" data-act="sel" data-w="${i}" data-t="${k}">${icon(TYPE[d.t][0])}<span>${d.n}</span></button>${older?`<button type="button" data-act="hist" data-w="${i}" aria-haspopup="menu" aria-expanded="${S.hist===i}" aria-label="${TX.tab.openedBefore}" title="${TX.tab.openedBeforeHint}">${icon('down')}</button>`:''}</div>`;}
  const d=D[x.d];
  return `<div class="workspace-tab" data-dw="${i}" data-dt="${k}"><button type="button" role="tab" aria-selected="${on}" data-act="sel" data-w="${i}" data-t="${k}" title="${d.n}">${icon(TYPE[d.t][0])}<span>${d.n}</span></button>
    <button type="button" data-act="close" data-w="${i}" data-t="${k}" title="${TX.tab.close}" aria-label="${TX.tab.closeDoc(d.n)}">${icon('x')}</button></div>`;
}
/* Everything opens in the general tab. While a single window holds nothing else, no tab is drawn: the page stands
   alone, and a button beside New holds what the tab offers. A second tab or window brings the tabs back
   (the maintainer, 2026-11-09). */
const solo=()=>S.wins.length===1&&!S.wins[0].tabs.some(x=>!x.general);
/* A window is C22's .workspace-window inside .workspace-windows: its own tab row, then the window (.workspace-main) with
   its head, the document and the status line. With several windows the one worked in carries data-focus. */
/* What the general tab offers while a single window has no tabs (solo): beside New in the top row. A phone has the sheet
   of the open documents instead (T-105). */
const winBtn=v=>`<button type="button" class="btn" data-variant="${v}" data-size="icon-sm" data-act="winmenu" aria-expanded="${!!S.ctx&&S.ctx.kind==='win'}" aria-label="${DM.windowAria}" title="${DM.windowTitle}">${icon('win')}</button>`;
const ghostBtn=(attrs,ico)=>`<button type="button" class="btn" data-variant="ghost" data-size="icon-sm" ${attrs}>${icon(ico)}</button>`;
function winHtml(w,i){
  const t=at(i),has=t&&t.d;
  /* Solo: no tab row, the window takes its place (C22). A phone has one window and no tab row: the open documents are a
     sheet of its bar (T-105). */
  const head=phone()?'':solo()?'':`<div class="workspace-tabs"><div role="tablist" aria-label="${TX.win.openIn(i+1)}">${w.tabs.map((x,k)=>tabHtml(x,k,i)).join('')}</div>
    ${ghostBtn(`data-act="tablist" data-w="${i}" aria-expanded="${S.tlist===i}" aria-label="${TX.win.allTabs}" title="${TX.win.allTabs}"`,'list')}${S.wins.length>1?ghostBtn(`data-act="closewin" data-w="${i}" aria-label="${TX.win.closeWindow}" title="${TX.win.closeWindow}"`,'x'):''}${i===S.wins.length-1&&S.mods.ai?ghostBtn(`${off('tool','aid')} data-act="aid" aria-pressed="${S.aid}" aria-label="${TX.win.ai}" title="${TX.win.ai}"`,'ai'):''}</div>`;
  /* The menus of the tab row open at their tab or button (S.menuAt), as C22's context menus. */
  const at0=S.menuAt||{x:0,y:0},pop=(S.newAt===i?newMenuHtml('tab'):'')+(S.tmenu&&S.tmenu.w===i?ctxMenu(TX.win.tab,tabMenuHtml(i,S.tmenu.t),S.tmenu.x,S.tmenu.y,' data-menu="tab"'):'')
    +(S.hist===i?ctxMenu(TX.win.openedBefore,`<div role="heading">${TX.win.openedBefore}</div>${olderOf(w).map(x=>`<button type="button" role="menuitem" data-act="open" data-id="${x}">${icon(TYPE[D[x].t][0])}${D[x].n}</button>`).join('')||`<div role="heading">${TX.win.nothingYet}</div>`}`,at0.x,at0.y,' data-menu="hist"'):'')
    +(S.tlist===i?ctxMenu(TX.win.tabsOf,`<div role="heading">${TX.win.tabsOf}</div>${w.tabs.map((x,k)=>`<button type="button" role="menuitemradio" data-act="sel" data-w="${i}" data-t="${k}" aria-checked="${k===w.a}">${x.d?icon(TYPE[D[x.d].t][0])+D[x.d].n:`<em>${TX.win.emptyGeneral}</em>`}</button>`).join('')}`,at0.x,at0.y,' data-menu="tabs"'):'');
  const ai=i===S.wins.length-1&&S.aid&&S.mods.ai?aiHtml():'';
  /* C22's drop zones of a window, hidden until a drag points at one. */
  const open=`<section class="workspace-window" data-win="${i}"${S.wins.length>1&&i===S.focus?' data-focus':''} aria-label="${TX.win.window(i+1)}">`;
  if(!has) return `${open}${head}${pop}<main class="workspace-main"><div data-drop-zone="start" hidden></div><div data-drop-zone="end" hidden></div><div data-drop-zone="here" hidden></div><section data-sc="${i}"><p class="text-muted-foreground">${TX.win.emptyTitle}<br>${TX.win.emptyHint}</p></section>${ai}</main></section>`;
  const d=D[t.d],{h,hs,to}=bodyHtml(t,i),mode=d.toc,ids=hs.map((x,j)=>to?to[j]:`w${i}h${j}`);
  /* On a phone the tools are in the menu ⋯ of the head of the screen (T-105); the sections stay a chip at the start of
     the page. */
  const ph=phone(),toolBtn=(attrs,ico)=>`<button type="button" class="btn" data-variant="ghost" data-size="icon-sm" ${attrs}>${icon(ico)}</button>`;
  /* The sections of the document: a menu under a small button in the tools, or a contents column beside the document. */
  const marker=hs.length&&mode==='marker'&&!t.src?`<div class="dropdown-menu"><button type="button" class="btn" data-variant="outline" data-size="xs" data-act="fly" data-w="${i}" aria-haspopup="menu" aria-expanded="${t.fly}" title="${TX.win.inDoc}">${icon('list')}<span>${TX.win.sections(hs.length)}</span></button><div data-popover data-align="end" aria-hidden="${!t.fly}"><div role="menu" aria-label="${TX.win.inDoc}"><div role="group"><div role="heading">${TX.win.inDoc}</div>${hs.map((x,j)=>`<button type="button" role="menuitem" data-act="jump" data-w="${i}" data-id="${ids[j]}"${t.at===ids[j]?' aria-current="true"':''}>${x}</button>`).join('')}</div></div></div></div>`:'';
  const lv=j=>d.blocks&&d.levels&&d.levels[j]>1?` data-level="${d.levels[j]}"`:'';
  /* Until the reader scrolls, the first section is the one they are in. */
  if(hs.length&&!ids.includes(t.at))t.at=ids[0];
  const toc=hs.length&&mode==='side'&&!t.src?`<nav class="toc" data-variant="compact" data-marker="bar" aria-label="${TX.win.contents}" data-reading="${i}">${hs.map((x,j)=>`<a href="#${ids[j]}" data-act="jump" data-w="${i}" data-id="${ids[j]}"${lv(j)}${t.at===ids[j]?' aria-current="true"':''}>${x}</a>`).join('')}</nav>`:'';
  const find=t.find?`<div class="input-group"><span data-align="inline-start" aria-hidden="true">${icon('search')}</span><input class="input" data-findq="${i}" type="search" value="${esc(t.q)}" placeholder="${TX.win.find}" aria-label="${TX.win.find}"><span data-align="inline-end" data-findc="${i}"></span><button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-align="inline-end" data-act="findnav" data-w="${i}" data-id="-1" aria-label="${TX.win.prevHit}" title="${TX.win.prevHit}">${icon('up')}</button><button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-align="inline-end" data-act="findnav" data-w="${i}" data-id="1" aria-label="${TX.win.nextHit}" title="${TX.win.nextHit}">${icon('down')}</button></div>`:'';
  /* The heading is not content. The path sits above the title in the head, the tags and what others may do to its right,
     the tools at the end. Created, changed and the rest are metadata. */
  const crumbs=placeOf(t.d),parts=String(crumbs).split(' › '),chain=crumbIds(t.d);
  /* Each place above a document of the workspace is a link that opens it (T-29); a place told as text stays text. */
  const place=`<nav class="breadcrumb" aria-label="${TX.win.path}" title="${crumbs}"><ol>${chain?chain.map((x,k)=>(k?`<li aria-hidden="true">${icon('chev')}</li>`:'')+`<li><a href="${addressOf(x)}" data-act="open" data-id="${x}" data-crumb>${D[x].n}</a></li>`).join(''):parts.map((x,k)=>(k?`<li aria-hidden="true">${icon('chev')}</li>`:'')+`<li><span>${x}</span></li>`).join('')}</ol></nav>`;
  const ac=othersOf(t.d),badge=ac==='edit'?'':`<span class="badge" data-variant="secondary" title="${TX.win.othersMay}">${icon(ac==='read'?'lock':'quote')}${ACC[ac]}</span>`;
  /* Reading or editing, as a large button left of the title: the state in words and icon, a click turns it (2026-11-09). */
  const ed=editing(t)&&d.blocks&&d.canEdit,mode2=a=>`<button type="button" class="btn" data-mode data-variant="outline" data-act="edit" data-w="${i}" ${a}>`;
  const status=d.blocks&&d.canEdit?`${mode2(`aria-pressed="${!!ed}" aria-label="${ed?TX.win.editing:TX.win.reading}" title="${ed?TX.win.editingHint:TX.win.readingHint}"`)}${icon(ed?'pencil':'book')}</button>`
    :d.blocks||d.doc?`${mode2(`disabled aria-label="${TX.win.readOnly}" title="${TX.win.readOnlyWhy(noEdit(t.d))}"`)}${icon('lock')}</button>`:'';
  const n=cmtCount(d);
  /* Tags and what others may do stand right of the path. */
  const marks=tagBadges(d.tags,'tagsearch')+badge;
  /* On a phone the tools are the menu ⋯ in the head of the screen; the sections and the field of Find stay at the start
     of the page (T-105). */
  const W_=TX.win,tools=ph?'':`<div role="toolbar" aria-label="${W_.tools}">${marker}${find}
    ${S.favs&&starId(t.d)?toolBtn(`data-act="fav" data-id="${t.d}" data-w="${i}" aria-pressed="${isFav(starId(t.d))}" aria-label="${isFav(starId(t.d))?TX.fav.remove:TX.fav.add}" title="${isFav(starId(t.d))?TX.fav.remove:TX.fav.add}"`,'star'):''}
    ${toolBtn(`data-act="find" data-w="${i}" aria-pressed="${t.find}" aria-label="${W_.find}" title="${W_.find}"`,'search')}
    ${d.doc?toolBtn(`data-act="src" data-w="${i}" aria-pressed="${t.src}" aria-label="${W_.source}" title="${W_.source}"`,'code'):''}
    ${S.wins.length<4?toolBtn(`data-act="split"${off('tool','split')} data-w="${i}" aria-label="${W_.alsoColumn}" title="${W_.alsoColumn}"`,'split'):''}
    ${cmtShown(t.d)?toolBtn(`data-act="cmt" data-w="${i}" aria-pressed="${t.cmt}" aria-label="${W_.comments}" title="${n?W_.commentsN(n):W_.comments}"${n?` data-count="${n}"`:''}`,'chat'):fromSource(t.d)?toolBtn(`disabled aria-label="${W_.comments}" title="${W_.noComments}"`,'chat'):''}
    ${toolBtn(`data-act="gear" data-w="${i}" aria-pressed="${t.gear}" aria-label="${W_.settings}" title="${W_.settings}"`,'gear')}
    <div class="dropdown-menu">${toolBtn(`data-act="menu" data-w="${i}" aria-haspopup="menu" aria-expanded="${S.menu===i}" aria-label="${W_.more}" title="${W_.more}"`,'more')}${S.menu===i?menuHtml(i):''}</div></div>`;
  /* The document column is C22's article.typeset with its width; the blocks of a page are its div[data-block] wrappers,
     and C22 keeps room for their handles beside it. A view (a list of to-dos, the month, a board, a saved search) stands
     straight in the window's section, as C22's views do. */
  const whead=`<header>${status}<div>${place}${marks}${ph?marker:''}<span data-fill></span>${tools}</div>${ph?find:''}<h1>${d.n}</h1>${d.desc?`<p>${d.desc}</p>`:''}${window.UDKinds?UDKinds.head(d):''}${window.UDFields?UDFields.head(d):''}</header>`;
  const inner=t.src?`<pre class="code-block" data-line-numbers data-art="${i}"><code>${sourceOf(d).map(l=>`<span>${esc(l)}</span>`).join('')}</code></pre>`:d.view?h:`<article class="typeset" data-width="${widthOf(t.d)}" data-art="${i}">${window.UDKinds&&!ed?UDKinds.findingsHtml(d):''}${h}</article>`;
  /* On a phone the head of the document scrolls with the page, at its start (T-105). */
  return `${open}${head}${pop}<main class="workspace-main">${ph?'':whead}<div data-drop-zone="start" hidden></div><div data-drop-zone="end" hidden></div><div data-drop-zone="here" hidden></div>${ed&&!t.src?edBarHtml(t.d,i):''}
    <section data-sc="${i}">${ph?whead:''}${toc}${inner}</section>${t.gear?gearHtml(t,i,hs.length>0):''}${t.cmt&&cmtShown(t.d)?cmtHtml(t,i):''}${ai}${statusHtml(d)}</main></section>`;
}
/* More in the tools of a window: C22's dropdown menu under its button, drawn open by this script. */
function menuHtml(i){return `<div data-popover data-align="end" aria-hidden="false"><div role="menu" aria-label="${TX.win.more}">${tabMenuHtml(i,S.wins[i].a)}</div></div>`;}
/* One menu for a tab, from a right click on it or from the dots: the same choices in both places. */
function tabMenuHtml(i,k){
  const w=S.wins[i],t=w.tabs[k],n=w.tabs.length,has=!!t.d,room=S.wins.length<4;
  const B=(act,label,extra='')=>`<button type="button" role="menuitem" data-act="${act}" data-w="${i}" data-t="${k}" ${extra}>${mi(act)}${label}</button>`;
  const M=TX.tabMenu;
  return [has?B('close',t.general?M.clear:M.close,`title="${M.middle}"`):'',n>1?B('closeothers',M.others):'',k<n-1?B('closeright',M.right):'',
    k>0?B('closeleft',M.left):'',B('closeall',M.all),
    has?'<hr role="separator">'+(t.general?B('keep',M.keep):B('dup',M.duplicate))+B('copypath',M.copyPath):'',
    has&&(room||S.wins.length>1)?'<hr role="separator">':'',has&&room?B('newwin',M.newLeft,`data-id="${i}"${off('tool','newwin')}`)+B('newwin',M.newRight,`data-id="${i+1}"${off('tool','newwin')}`):'',
    has&&i>0?B('move',M.moveLeft,`data-id="${i-1}"`):'',has&&i<S.wins.length-1?B('move',M.moveRight,`data-id="${i+1}"`):'',
    S.wins.length>1?'<hr role="separator">'+B('closewin',M.closeWindow):''].join('');
}
function closeWhere(i,keep){
  const w=S.wins[i],cur=w.tabs[w.a];
  if(w.tabs[0]&&w.tabs[0].general&&!keep(0))Object.assign(w.tabs[0],newTab(null,true));
  w.tabs=w.tabs.filter((t,j)=>t.general||keep(j));
  const c=w.tabs.indexOf(cur);w.a=c>=0?c:Math.max(0,w.tabs.length-1);compact();
}
/* New always lands somewhere: in the chosen collection, or in Quick notes. The last choice stays. */
function newMenuHtml(where){
  const into=S.into,q=into==='qn',caps=t=>`<h3 class="text-muted-foreground text-xs font-semibold tracking-wider uppercase">${t}</h3>`;
  /* C22's New of the top row: where it goes as segments, a field, a hint, templates and types as entries of a grid. */
  const Q=TX.quick,body=`<div class="flex items-center gap-2 text-sm"><span class="text-muted-foreground">${Q.into}</span><div class="button-group flex-wrap" role="group" aria-label="${Q.where}">${[['qn',Q.notes,'note'],...C.filter(c=>!isDeco(c.id)).map(c=>[c.id,c.n,c.i])].map(x=>`<button type="button" class="btn" data-variant="outline" data-size="xs" data-act="into" data-id="${x[0]}" aria-pressed="${into===x[0]}"${x[0]==='qn'?off('tool','qn'):''}>${icon(x[2])}${x[1]}</button>`).join('')}</div></div>
    <input class="input" data-quick data-keep="quick" placeholder="${q?Q.typeNote:Q.typePage}" aria-label="${Q.newLabel}">
    <p class="text-muted-foreground text-sm">${q?Q.card:Q.page(C.find(c=>c.id===into).n)}</p>
    ${!q&&D[into]&&D[into].db&&S.tpls.length?`${caps(Q.template)}<div class="grid grid-cols-2 gap-2">${S.tpls.map(x=>`<a href="#" class="item" data-variant="outline" data-size="sm" data-act="newtpl" data-id="${x.id}"><figure>${icon('page')}</figure><section><h4 class="font-semibold">${esc(x.n)}</h4><p class="text-muted-foreground line-clamp-2 text-xs">${esc(x.desc||x.place)}</p></section></a>`).join('')}</div>`:''}
    ${q?`<p class="text-muted-foreground text-sm">${Q.pick}</p>`:`${caps(Q.startAs)}<div class="grid grid-cols-2 gap-2">${addTypes().map(k=>{const l=later('add',k);return `<a${l?` aria-disabled="true" data-later="1" title="${Q.later}"`:` href="#" data-act="newdoc" data-id="${k}"`} class="item" data-size="sm"><figure>${icon(TYPE[k][0])}</figure><section><h4>${k==='page'?Q.pageMd:TYPE[k][1]}</h4></section></a>`;}).join('')}</div>`}`;
  /* In the top row it is the popover of the New button; from the tab row of a window a card at the place of the double
     click. */
  if(where==='bar')return `<div data-popover aria-hidden="false" class="w-80" data-menu="quick" role="dialog" aria-label="${Q.newLabel}"><div class="flex flex-col gap-3">${body}</div></div>`;
  const p=S.newPos||{x:16,y:16};
  return `<section class="card fixed z-50 w-80 gap-3 py-3 shadow-lg" data-menu="quick" role="dialog" aria-label="${Q.newLabel}" data-style="left:${p.x}px;top:${p.y}px"><div class="flex flex-col gap-3 px-3">${body}</div></section>`;
}
/* What New keeps of typed text: a note in Quick notes, or a page at the top of the chosen collection. The New of the top
   row and the sheet of the phone (T-105) both end here; false where nothing was made (a toast says why). */
function keepTyped(v){
  S.newAt=null;
  if(S.into==='qn'&&S.canCreate){quickNote(v);return true;}
  if(S.into==='qn'){D.qn.notes.unshift({h:'',b:v});openDoc('qn');}
  else if(D[S.into]&&D[S.into].db)createPage(S.into,v.split('\n')[0].slice(0,200));
  else if(madeHere(S.into)){toast(madeHere(S.into)+'.');return false;}
  else openDoc(createIn(S.into,'page',v));
  return true;
}
function createIn(cid,k,text){
  const id='new'+(++S.newN),first=(text||'').split('\n')[0].trim();
  const Q=TX.quick;D[id]={t:k,n:first?first.slice(0,48):Q.newThing(TYPE[k][1]),w:'slim',toc:'marker',tags:[],kids:[],path:Q.notSaved,by:Q.you,ch:Q.now,vis:Q.asColl,...none,stat:Q.stat,
    html:text?`<p>${esc(text)}</p>`:`<p class="text-muted-foreground text-sm">${Q.empty}</p>`};
  C.find(c=>c.id===cid).top.unshift(id);S.open[cid]=true;rebuildPlaces();S.just=id;return id;
}
/* Files and Resources are contexts of the left list. What they open lands in the same windows as everything else. */
TYPE.dir=['folder',TX.types.dir];TYPE.res=['db',TX.types.res];
/* i18n:mock */
const FILEROWS={'~':[['scans/','folder','–','Oct 12',''],['notes-2026.md','page','2 KB','today',''],['travel-expenses.xlsx','excel','40 KB','Oct 30','']],
  '~/scans':[['receipt-oct.pdf','page','220 KB','Oct 12','']],
  '':[['operations/','folder','–','Oct 31','Operations'],['projects/','folder','–','today','Projects']],
  operations:[['network/','folder','–','Oct 28','Network'],['on-call.md','page','4 KB','Oct 29','On-call handbook'],['site-logs/','folder','–','Oct 31','Site logs']],
  'operations/network':[['plan.md','page','6 KB','today','Network plan'],['plan/','folder','–','Oct 28','Network plan (children)'],['rack-photo.jpg','images','2.1 MB','Sep 11',''],['walkthrough.mp4','video','48 MB','Oct 12','Site walkthrough']],
  'operations/network/plan':[['vlans.md','page','1 KB','Oct 28','VLAN list']],
  projects:[['tower.md','page','3 KB','Oct 31','Tower 50 m'],['tower/','folder','–','today','Tower 50 m (children)'],['old-offer.pdf','page','410 KB','Mar 04','']],
  'projects/tower':[['tower-dimensions.xlsx','excel','88 KB','today','Tower dimensions'],['photos/','images','34 MB','Oct 18','Site photos'],['kickoff.pptx','slides','6 MB','Sep 30','Kickoff slides'],['~$tower-dimensions.xlsx','excel','hidden','today','hidden: lock file']]};
const FILEDOC={'on-call.md':'hand','plan.md':'plan','tower.md':'tower','tower-dimensions.xlsx':'dims','photos/':'photos','site-logs/':'logs','vlans.md':'vlans','walkthrough.mp4':'walk','kickoff.pptx':'deck'};
const FILETAGS={'network/':'network','on-call.md':'on-call','plan.md':'network','rack-photo.jpg':'hardware','tower.md':'tower','tower-dimensions.xlsx':'tower','photos/':'tower'};
const subOf=(dir,x)=>(dir?dir+'/':'')+x[0].replace(/\/$/,'');
const isDir=(dir,x)=>x[0].endsWith('/')&&!!FILEROWS[subOf(dir,x)];
const fileTarget=(dir,x)=>isDir(dir,x)?'dir:'+subOf(dir,x):FILEDOC[x[0]]||'file:'+subOf(dir,x);
const pseudo=(id,o)=>{D[id]={w:'wide',toc:'marker',tags:[],kids:[],uses:{},usedIn:[],...o};};
const openBtn=(id,label,icon)=>`<a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="${id}">${icon?ic(icon)+' ':''}${label}</a>`;
Object.keys(FILEROWS).forEach(dir=>{
  const rows=FILEROWS[dir].map(x=>{const hid=x[2]==='hidden',r=[hid?x[0]:openBtn(fileTarget(dir,x),x[0]),x[2],x[3],x[4]?x[4]:`<span class="text-destructive">${TX.mockFiles.notPlaced}</span>`,FILETAGS[x[0]]?'#'+FILETAGS[x[0]]:''];r.dim=hid;return r;});
  const M=TX.mockFiles;pseudo('dir:'+dir,{t:'dir',n:dir==='~'?M.myFiles:dir===''?M.share:dir.split('/').pop()+'/',path:dir==='~'?M.ownFolder:dir===''?M.theShare:dir+'/',place:M.files+' › '+(dir.startsWith('~')?dir.replace('~',M.myFiles):M.share+(dir?' › '+dir:'')),vis:dir.startsWith('~')?M.onlyYou:M.follows,stat:M.entries(FILEROWS[dir].length),
    html:`<div class="alert"><section>${M.note}</section></div>`+tableHtml(M.head,rows)});
  FILEROWS[dir].forEach(x=>{if(x[4]||x[2]==='hidden'||isDir(dir,x))return;pseudo('file:'+subOf(dir,x),{t:'dir',n:x[0],path:subOf(dir,x),place:M.files+' › '+dir,vis:M.follows,stat:x[2],tags:FILETAGS[x[0]]?[FILETAGS[x[0]]]:[],html:`<div class="alert"><section>${M.unplaced}</section></div>`});});
});
TYPE.mail=['mail',TX.types.mail];
/* i18n:mock */
const MAILS=[{id:5,box:'sent',from:'To J. Roth',date:'Oct 27',unread:false,subj:'Antenna swap',body:'Done, noted in the handbook.'},{id:6,box:'archive',from:'Supplier desk',date:'Sep 02',unread:false,subj:'Old offer',body:'Thanks for your interest.'},{id:1,box:'inbox',from:'J. Roth',date:'09:12',unread:true,subj:'Crane on Tuesday',body:'The crane company confirmed Tuesday at seven. Can you check the tower dimensions before then?'},
 {id:2,box:'inbox',from:'Supplier desk',date:'Mon',unread:true,subj:'Your switch license',body:'The license for your core switches runs out at the end of the month.'},
 {id:3,box:'inbox',from:'M. Sander',date:'Oct 30',unread:false,subj:'On-call handbook',body:'Please look at the new escalation levels in the handbook.'},
 {id:4,box:'inbox',from:'A. Keller',date:'Oct 28',unread:false,subj:'Rack photo',body:'New photo is on the share, but not placed yet.'}];
MAILS.forEach(m=>{const L=TX.mockMail;pseudo('mail:'+m.id,{t:'mail',n:m.subj,w:'slim',path:L.path,place:L.mail+' › '+m.box,vis:TX.mockFiles.onlyYou,stat:L.one,
  html:`<dl><dt>${L.from}</dt><dd>${m.from}</dd><dt>${L.to}</dt><dd>${L.you}</dd><dt>${L.date}</dt><dd>${m.date}</dd></dl><p>${m.body}</p><div class="alert"><section>${L.reply}</section></div>`});});
function diskRow(dir,x){
  const id=fileTarget(dir,x),folder=isDir(dir,x),sub=subOf(dir,x),t=at(S.focus),cur=t&&t.d===id,open=kidsOpen(id);
  const kids=folder?FILEROWS[sub].filter(y=>y[2]!=='hidden'):[];
  return `<li><div>${toggleHtml(id,x[0],folder,open)}<button type="button" data-act="open" data-id="${id}" title="${x[0]}"${cur?' aria-current="page"':''}>${icon(TYPE[x[1]][0])}<span>${x[0]}</span></button>${!x[4]&&dir?`<small title="${TX.mockFiles.unplacedHint}">△</small>`:''}</div>
    ${folder&&open?`<ul>${kids.map(y=>diskRow(sub,y)).join('')}</ul>`:''}</li>`;
}
/* i18n:mock */
const RESROWS={
 values:[['tower.height','50 m','tower-dimensions.xlsx','4 documents'],['router.ip','192.0.2.1','_values.yaml','2 documents']],
 snippets:[['customers','SQL','3 documents'],['maintenance-note','Text','7 documents']],
 dbs:[['Inventory','Database','Projects','1 view','#hardware'],['Open tickets','Database view','Operations › Network','1 document','#network'],['Weekly export','Database view','△ not placed','0 documents','']],
 ext:[['Ticket system','REST','4 min','✓ working'],['Supplier list','CSV','2 d','△ last good state']]};
const RES=[
 {id:'values',n:TX.res.values,m:'M-3',i:'list',head:TX.res.valueHead,rows:RESROWS.values},
 {id:'snippets',n:TX.res.snippets,m:'M-3',i:'code',head:TX.res.snippetHead,rows:RESROWS.snippets},
 {id:'dbs',n:TX.res.dbs,m:'M-4',i:'db',head:TX.res.dbHead,rows:RESROWS.dbs},
 {id:'ext',n:TX.res.ext,m:'M-4',i:'box',head:TX.res.extHead,rows:RESROWS.ext}];
/* i18n:mock */
const RESDOC={Inventory:'inv','Open tickets':'tickets'};
/* A row of a real group carries its own key and a link to where it lives. */
const resTarget=(g,r)=>r.key||RESDOC[r[0]]||`res:${g.id}/${r[0]}`;
function resPseudos(g){
  const L=TX.resource,note=g.real?g.note:`<div class="alert"><section>${L.noFolder(g.m)}</section></div>`;
  pseudo('res:'+g.id,{t:'res',n:g.n,path:L.notFile,place:L.resources,vis:g.real?L.mayRead:L.everyone,stat:L.entries(g.rows.length),
    html:note+tableHtml(g.head,g.rows.map(r=>[openBtn(resTarget(g,r),r[0]),...r.slice(1)]))});
  g.rows.forEach(r=>{if(!RESDOC[r[0]])pseudo(resTarget(g,r),{t:'res',n:r[0],path:L.notFile,place:L.resources+' › '+g.n,vis:g.real?L.mayRead:L.everyone,stat:g.n,
    html:tableHtml(L.fieldHead,g.head.map((h,k)=>[h,r[k]]))+(r.link?`<p>${L.livesIn} ${r.link}</p>`:'')});});
}
RES.forEach(resPseudos);
/* With a database, values and snippets are real (M-3): what the viewer may read, from /api/values and /api/snippets.
   Databases and external sources stay the mock-up of the first build until M-4, and say so. */
const SNIPKIND=TX.resource.kinds;
async function loadResources(){
  const get=async u=>{const r=await fetch(u,{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));return r.json();};
  try{
    const [vals,snips]=await Promise.all([get('/api/values'),get('/api/snippets')]);
    const L=TX.resource,used=n=>n?L.places(n):L.unused,link=x=>`<a href="${esc(x.url)}">${esc(x.title)}</a>`;
    const real=(id,head,note,list,cells)=>{const g=RES.find(x=>x.id===id);g.real=true;g.head=head;g.note=`<div class="alert"><section>${note}</section></div>`;
      g.rows=list.map((x,i)=>{const r=cells(x);r.key=`res:${id}/${i}`;r.link=link(x);return r;});resPseudos(g);};
    real('values',L.valueHead,L.valueNote,vals,x=>[esc(x.name),esc(x.text),esc(x.title),used(x.uses)]);
    real('snippets',L.snippetHead,L.snippetNote,snips,x=>[esc(x.text)||'#'+esc(x.ref.split('#')[1]),SNIPKIND[x.kind]||'',esc(x.title),used(x.uses)]);
    render();
  }catch(e){/* the mock-up stays */}
}
/* A window goes when only its empty general tab is left, unless it is the last window. */
function compact(){
  const f=S.wins[S.focus],gone=w=>w.tabs.length<=1&&!(w.tabs[0]&&w.tabs[0].d);
  S.wins=S.wins.filter(w=>!gone(w));if(!S.wins.length)S.wins=[{tabs:[newTab(null,true)],a:0,hist:[]}];
  S.wins.forEach(w=>{if(w.a>=w.tabs.length)w.a=w.tabs.length-1;if(w.a===0&&!w.tabs[0].d&&w.tabs.length>1)w.a=1;});
  S.focus=Math.max(0,S.wins.indexOf(f));
}
const MODS=['mail','private','bookmarks','news','ai','network','lists','video','slides','notes'].map(id=>[id,...TX.mods[id]]);
const MODTYPE={bookmark:'bookmarks',todo:'lists',kanban:'lists',video:'video',slides:'slides',notes:'notes',ipnet:'network',devices:'network'};
const shown=id=>{const m=MODTYPE[D[id].t];return !m||S.mods[m];};
const STAGES=[50,84,116,172],STAGENAMES=TX.look.stages.map((n,i)=>[String(i),n]);
const seg3=(act,opts,cur)=>segs(act,opts,cur);
const plink=(href,label)=>`<a class="btn" data-variant="outline" data-size="xs" href="${href}">${label}</a>`;
/* An entry of a panel list (C22's framed small .item): a name, a quiet line below it, a mark at its end. */
const pitem=(tag,attrs,name,sub,side)=>`<${tag} class="item" data-variant="outline" data-size="sm" role="listitem" ${attrs}><section><h4>${name}</h4>${sub?`<p class="text-muted-foreground text-xs">${sub}</p>`:''}</section>${side?`<aside>${side}</aside>`:''}</${tag}>`;
const onOff=on=>`<span class="badge" data-variant="${on?'secondary':'outline'}">${on?'✓ '+TX.look.on:'✗ '+TX.look.off}</span>`;
const plabel=t=>`<h4 class="text-sm font-medium">${t}</h4>`;
function settingsHtml(sec){
  let b='';const L=TX.look;
  if(sec==='look') b=`${ptitle(L.appearance)}${prow(L.theme,seg3('theme',Object.entries(L.themes),S.theme))}
    ${prow(L.scale,`<div class="button-group" role="group" aria-label="${L.scale}">${pbtn(`data-act="scale" data-id="-10" aria-label="${L.smaller}"`,'−')}${pbtn(`data-act="scale" data-id="0" title="${L.backTo}"`,S.scale+'%')}${pbtn(`data-act="scale" data-id="10" aria-label="${L.larger}"`,'+')}</div>`)}`;
  if(sec==='navi') b=`${ptitle(L.navigation)}
    ${plabel(L.clicks)}${hint(L.clicksHint)}
    ${plabel(L.lists)}<label class="flex flex-wrap items-center justify-between gap-3" for="limit"><span class="text-sm">${L.openUpTo}</span><div class="input-group w-32"><input class="input" id="limit" type="number" min="0" max="50" value="${S.limit}"><span data-align="inline-end">${L.children}</span></div></label>
    ${plabel(L.width)}
    ${prow('Nav1',seg3('s1',STAGENAMES,S.s1))}${prow('Nav2',seg3('s2',STAGENAMES,S.s2))}
    ${prow('Nav3',pbtn(`data-act="w3reset" title="${L.backDefault}"`,L.reset(S.w3)))}`;
  if(sec==='docs') b=`${ptitle(L.documents)}${prow(L.openFor,seg3('openedit',[['false',L.reading],['true',L.editing]],!!S.openEdit))}
    ${hint(L.openHint)}`;
  if(sec==='lang') b=ptitle(TLANG.title)+prow(TLANG.row,seg3('lang',[['en','English'],['de','Deutsch']],UDI18n.lang))+hint(TLANG.hint);
  if(sec==='notif') b=ptitle(L.notifications)+hint(L.notifHint);
  return panel(`${b}${sec==='lang'?'':hint(L.keepHint)}`);
}
const ADMINTXT=TX.admin;
function adminHtml(sec){
  /* Users and groups are the tab Rights (rights.js), shown here too for the administration in the profile (ADR-16, ADR-29). */
  if(sec==='users'&&S.real&&window.UDRights) return UDRights.nav3('users',S.user)+UDRights.nav3('groups',S.user);
  if(sec==='audit'&&S.real&&window.UDRights) return UDRights.nav3('log',S.user);
  if(sec==='signin') return panel(`${ptitle(ADMINTXT.signin[0])}${hint(ADMINTXT.signinHint)}`);
  if(sec==='mods'&&!document.getElementById('root').hasAttribute('data-demo')) return panel(`${ptitle(ADMINTXT.modules)}<div class="item-group" role="list">${(S.modules||[]).map(m=>pitem('article','',esc(m.name),esc(m.description),onOff(m.on))).join('')}</div>${hint(ADMINTXT.offHint)}<div class="flex flex-wrap gap-1.5">${S.user.admin?plink('/admin/modules',ADMINTXT.switchModules):''}${plink('/account/modules',ADMINTXT.hideForMe)}</div>`)+(S.user.admin&&S.recents?panel(`${ptitle(TX.viewed.admin)}${hint(TX.viewed.modes[S.recents])}${hint(TX.viewed.adminHint)}`,' data-recents-mode'):'');
  /* What a deletion at the same moment as making something below it left alive in the trash (T-52): a page of the server. */
  /* Sources of outside systems (T-61): sources.js fills it, only while the module Sources is on. */
  if(sec==='src'&&S.real&&window.UDSources&&UDSources.on()) return panel('<section data-sources-admin></section>');
  if(sec==='store'&&S.real&&S.user.admin) return panel(`${ptitle(ADMINTXT[sec][0])}${hint(ADMINTXT[sec][1])}<div class="flex flex-wrap gap-1.5">${plink('/admin/trash',ADMINTXT.trash)}${(S.modules||[]).some(m=>m.id==='ai'&&m.on)?plink('/admin/ai',ADMINTXT.ai):''}</div>`);
  if(sec!=='mods') return panel(`${ptitle(ADMINTXT[sec][0])}${hint(ADMINTXT[sec][1])}`);
  return panel(`${ptitle(ADMINTXT.modules)}<div class="item-group" role="list">${MODS.map(m=>pitem('button',`type="button" data-act="mod" data-id="${m[0]}" aria-pressed="${S.mods[m[0]]}"`,m[1],m[2],onOff(S.mods[m[0]]))).join('')}</div>${hint(ADMINTXT.offAdminHint)}`);
}
/* A row of a list in nav3 that opens one thing (C22 tree row); the column at its end is a small. */
const listRow=(id,ico,label,side='')=>{const t=at(S.focus);return `<li><div><span data-toggle aria-hidden="true"></span><button type="button" data-act="open" data-id="${id}" title="${label}"${t&&t.d===id?' aria-current="page"':''}>${icon(ico)}<span>${label}</span></button>${side?`<small>${side}</small>`:''}</div></li>`;};
const colLabel=t=>`<span class="workspace-label"><span>${t}</span></span>`;
/* A quiet line in nav3: the size of the hints there (the old block set 13px for everything in nav3). */
const muted=t=>`<p class="text-muted-foreground text-xs">${t}</p>`;
/* i18n:mock */
const BM=[{id:'bar',n:'Toolbar',i:'star',items:[{n:'Ticket system',u:'https://tickets.example.com',d:'Open tickets of the team.'},{n:'Supplier portal',u:'https://supplier.example.net',d:'Orders and licenses.'},{n:'Weather radar',u:'https://weather.example.org',d:'Before crane work.'}]},
  {id:'work',n:'Work',i:'folder',items:[{n:'Switch manual',u:'https://docs.example.com/switch',d:'Firmware 9, chapter on VLANs.'},{n:'Crane company',u:'https://crane.example.net',d:'Booking and phone numbers.'}]},
  {id:'read',n:'Reading list',i:'list',items:[{n:'Antenna mounting guide',u:'https://example.org/antenna',d:'Read before the mounting.'}]}];
/* i18n:mock */
const FEEDS=[{id:'all',n:'All',i:'list'},{id:'blog',n:'Project blog',i:'globe'},{id:'sec',n:'Security notes',i:'shield'},{id:'rel',n:'Release notes',i:'flag'}];
/* i18n:mock */
const NEWS=[{id:1,f:'sec',date:'09:40',unread:true,h:'Switch firmware 9.4 fixes a login flaw',b:'The vendor advises the update for all core switches. A made-up entry.'},
  {id:2,f:'rel',date:'Mon',unread:true,h:'Office suite 26.2 is out',b:'Better import of slides. A made-up entry.'},
  {id:3,f:'blog',date:'Oct 30',unread:false,h:'How we document a tower build',b:'A short story about pages, values and photos. A made-up entry.'}];
/* Private: only its user sees it. Each entry is a view like any other: nav1 opens its lists in nav2, nav2 opens one in nav3, nav3 opens into the active window. */
const PRIVV=[['todo','check'],['cal','cal'],['time','clock'],['vac','sun'],['notes','note']].map(([id,ico])=>[id,TX.priv.views[id],ico]);
/* i18n:mock */
const TL=[{id:'mine',n:'My to-dos',i:'check',items:[{t:'Renew the first aid course',done:false,due:'Nov 20'},{t:'Hand in travel expenses',done:true},{t:'Plan the winter holidays',done:false}]},
  {id:'shop',n:'Shopping',i:'list',items:[{t:'Cable ties',done:false},{t:'Labels',done:false},{t:'Gloves',done:true}]},
  {id:'car',n:'Car',i:'list',items:[{t:'Winter tyres',done:false,due:'Nov 14'},{t:'Inspection',done:false,due:'Dec 02'}]}];
/* i18n:mock */
const CALS=[{id:'me',n:'Personal',i:'cal',ev:{3:'Dentist',12:'Review',24:'Vacation',25:'Vacation'}},{id:'team',n:'Team',i:'user',ev:{7:'Crane call',18:'Team lunch'},src:'Shared by the project team'},{id:'hol',n:'Holidays',i:'globe',ev:{1:'Public holiday'},src:'Imported from a calendar file'}];
/* i18n:mock */
const BOARDS=[{id:'quick',n:'Quick notes',i:'note',doc:'qn'},{id:'ideas',n:'Ideas',i:'spark',doc:'nb:ideas'}];
const SORT={todo:TL,cal:CALS,notes:BOARDS,bookmarks:BM};
/* The choice of the language (T-32, T-179), kept at the account and in this browser (i18n.js); a change loads the page
   again. */
const TLANG=UDI18n.table('language', {
    title: 'Language',
    row: 'Interface',
    hint: 'Until you choose, the interface follows the language of the browser. Your account keeps the choice; choosing loads the page again.',
  });
const PROFSET=[['acct','user'],['look','sun'],['navi','panel'],['docs','page'],['lang','globe'],['notif','mail']].map(([id,ico])=>[id,id==='lang'?TLANG.title:TX.prof.set[id],ico]);
const PROFADM=[['mods','grid'],['users','user'],['src','db'],['store','hd'],['signin','lock'],['audit','list']].map(([id,ico])=>[id,TX.prof.adm[id],ico]);
/* A to-do in nav3 is C22's small entry with its checkbox (done is checked and struck through); its title opens it. */
const tickRow=(l,k,x)=>{const t=at(S.focus),id=`ti:${l.id}/${k}`;return `<label class="item" data-size="xs" role="listitem"${t&&t.d===id?' aria-current="page"':''}><input class="input" type="checkbox" data-act="tick" data-l="${l.id}" data-id="${k}" aria-label="${TX.coll.done(esc(x.t))}"${x.done?' checked':''}><section><h4><button type="button" data-act="open" data-id="${id}" title="${esc(x.t)}">${esc(x.t)}</button></h4></section>${x.due?`<aside><time>${x.due}</time></aside>`:''}</label>`;};
/* Private lists follow the rule of collections: a click opens one and closes what is not kept open, a double click keeps one open. */
function privPart(v,sec){
  const R=TX.priv,D_=R.weekdays,pinned=(S.spin[v]||{})[sec],hd=(n,doc,add='')=>`<section><header data-sechead="${sec}"><a href="#" data-act="open" data-id="${doc}" title="${R.open(esc(n))}">${pinned?pinMark():''}<span>${esc(n)}</span></a>${add}</header>`;
  if(v==='todo'){const l=TL.find(x=>x.id===sec);if(!l)return '';return hd(l.n,'tl:'+l.id,newBtn(`data-act="tadd" data-id="${l.id}" aria-label="${R.addTodoIn(esc(l.n))}" title="${R.addTodo}"`))+`<div class="item-group" role="list">${l.items.map((x,k)=>tickRow(l,k,x)).join('')}</div></section>`;}
  if(v==='cal'){const cs=sec==='all'?CALS:CALS.filter(c=>c.id===sec);if(!cs.length)return '';const ev=cs.flatMap(c=>Object.entries(c.ev).map(([d,n])=>[+d,n,c])).sort((a,b)=>a[0]-b[0]);
    return hd(sec==='all'?R.allCalendars:cs[0].n,'cal:'+sec)+`<ul class="workspace-tree">${ev.map(e=>listRow(`ev:${e[2].id}/${e[0]}`,'clock',e[1],R.nov(e[0]))).join('')}</ul>${sec!=='all'&&cs[0].src?`<p class="text-muted-foreground text-xs">${cs[0].src}.</p>`:''}</section>`;}
  if(v==='time'){const P={week:['priv:time',R.thisWeek,[[D_[0],'8:12'],[D_[1],'8:27'],[D_[2],'7:45'],[D_[3],'7:16']]],last:['time:last',R.lastWeek,[[D_[0],'8:00'],[D_[1],'8:05'],[D_[2],'8:30'],[D_[3],'7:50'],[D_[4],'6:10']]],oct:['time:oct',R.october,[[R.week(40),'39:10'],[R.week(41),'40:05'],[R.week(42),'38:20'],[R.week(43),'40:00']]]}[sec];if(!P)return '';
    return hd(P[1],P[0])+`<ul class="workspace-tree">${P[2].map(r=>listRow(P[0],'cal',r[0],r[1])).join('')}</ul></section>`;}
  if(v==='vac'){const P={y26:['priv:vac','2026',[[R.mar+' 02 – 13',R.days(10)+' ✓'],[R.jul+' 20 – 27',R.days(8)+' ✓'],[R.nov('24 – 28'),R.days(5)+' △']]],y27:['vac:27','2027',[]]}[sec];if(!P)return '';
    return hd(P[1],P[0])+`<ul class="workspace-tree">${P[2].map(r=>listRow(P[0],'sun',r[0],r[1])).join('')}</ul></section>`;}
  if(v==='notes'){const b=BOARDS.find(x=>x.id===sec);if(!b)return '';const ns=D[b.doc].notes;return hd(b.n,b.doc)+`<ul class="workspace-tree">${ns.map(n=>listRow(b.doc,'note',esc(n.h||n.b.split('\n')[0]))).join('')}</ul></section>`;}
  return '';
}
function privNav3(v){
  const lock=navLabel('lock',TX.priv.onlyYou),so=S.so[v]||{};
  const parts=SECTIONS[v]().filter(x=>so[x[0]]).map(x=>privPart(v,x[0])).join('');
  return `<div id="tree">${lock}${parts||muted(TX.priv.nothingOpen)}</div>`;
}
/* The time tracking (module Time, docs/time-tracking.md): with the module on, Time and Vacation of the private area are
   EightPerDay's pages, each opened like a document; its window shows the page in a frame of the same origin, which
   timetracking.js keeps over the window. With the module off they are gone. */
const timeReal=v=>S.real&&S.timeOn&&(v==='time'||v==='vac')&&!!window.UnderDocTime;
TYPE.epd=['clock',TX.types.epd];
function timePseudos(){
  if(!window.UnderDocTime)return;
  const T=TX.time;[...UnderDocTime.pages,...UnderDocTime.leave].forEach(p=>pseudo('epd:'+p.path,{t:'epd',n:p.name,path:T.path,
    place:T.place,vis:T.vis,by:T.by,ch:'',stat:T.stat,src:'/time'+p.path}));
}
function timeNav3(v){
  const lock=navLabel('lock',TX.time.lock);
  const list=v==='vac'?UnderDocTime.leave:UnderDocTime.pages;
  return `<div id="tree">${lock}<ul class="workspace-tree">${list.map(p=>listRow('epd:'+p.path,p.icon,p.name)).join('')}</ul></div>`;
}
/* The app password for SMB (ADR-30): the Samba user, a new password shown once, the shares this account reaches. */
function sambaHtml(){
  if(S.samba===undefined){S.samba=null;fget('/api/samba').then(x=>{S.samba=x;render();}).catch(()=>{S.samba={on:false};});}
  const sm=S.samba;if(!sm||!sm.on)return '';
  const M=TX.samba,share=ptitle(M.share),noShare=`<li>${M.noShare}</li>`;
  const pass=S.sambaPass?note(M.shownOnce(esc(S.sambaPass.name),esc(S.sambaPass.password)),' data-samba-password'):'';
  if(sm.domain&&!sm.has)return panel(`${share}${hint(sm.suggest?M.domainHint(esc(sm.suggest)):M.noDomainName)}${sm.suggest?`<div>${pbtn('data-act="sambadomain"',M.useDomain)}</div>`:''}`,' data-samba data-samba-domain');
  if(!sm.has)return panel(`${share}${hint(M.intro)}<div class="flex flex-col gap-1.5"><label class="label" for="udsamba">${M.userName}</label><input class="input" data-size="sm" id="udsamba" data-samba-name data-keep value="${esc(sm.suggest||'')}" aria-label="${M.userAria}"></div><div>${pbtn('data-act="sambanew"',M.make)}</div>${pass}`,' data-samba');
  /* Saves over SMB a quota turned away stay on the share without a version, until there is room (ADR-30). */
  const refused=(sm.refused||[]).length?`<div class="alert" data-variant="warning" role="status" data-samba-refused><h2>${M.notTaken}</h2><section><ul>${sm.refused.map(x=>`<li><code>${esc(x.library)}/${esc(x.path)}</code>: ${esc(x.why)}</li>`).join('')}</ul>${M.stay}</section></div>`:'';
  if(sm.domain)return panel(`${share}${hint(M.domainAccount(esc(sm.name)))}<ul class="text-muted-foreground text-xs" data-samba-shares>${(sm.shares||[]).map(s=>`<li><code>${esc(s)}</code></li>`).join('')||noShare}</ul>${refused}<div class="flex flex-wrap gap-1.5">${pbtn('data-act="sambadel"',M.stopAccount)}</div>`,' data-samba data-samba-domain');
  return panel(`${share}${hint(M.account(esc(sm.name)))}<ul class="text-muted-foreground text-xs" data-samba-shares>${(sm.shares||[]).map(s=>`<li><code>${esc(s)}</code></li>`).join('')||noShare}</ul>${refused}<div class="flex flex-wrap gap-1.5">${pbtn('data-act="sambanew"',M.newPass)}${pbtn('data-act="sambadel"',M.removePass)}</div>${pass}`,' data-samba');
}
function sambaAct(act){
  if(act==='sambanew'){const f=document.querySelector('[data-samba-name]');
    fsend('/api/samba/password','POST',{name:f?f.value:''}).then(a=>{S.sambaPass=a;S.samba=undefined;render();}).catch(e=>toast(e.message));}
  if(act==='sambadomain')fsend('/api/samba/domain','POST',{}).then(()=>{S.samba=undefined;render();}).catch(e=>toast(e.message));
  if(act==='sambadel'&&window.confirm(S.samba&&S.samba.domain?TX.samba.askStop:TX.samba.askRemove))
    fsend('/api/samba/password','DELETE').then(()=>{S.sambaPass=null;S.samba=undefined;render();}).catch(e=>toast(e.message));
}
/* The account: C22's entry with the avatar, the groups as badges, then its links. */
function accountHtml(){
  const u=S.user;
  return panel(`<div class="item" data-size="sm" data-who><figure><span class="avatar"><span>${esc(u.initials)}</span></span></figure><section><h4>${esc(u.name)}</h4><p class="text-muted-foreground text-xs break-words">${esc(u.email||u.login)}</p></section></div><div class="flex flex-wrap gap-1">${u.groups.map(g=>`<span class="badge" data-variant="outline">${esc(g)}</span>`).join('')}</div>
    ${hint(`${TX.account.gate}${u.agent?' '+TX.account.agent:''}`)}<div class="flex flex-wrap gap-1.5">${plink('/.tinysesam/logout',TX.account.signOut)}</div>`)+viewedProfile()+sambaHtml()+(window.UDSources&&UDSources.on()?panel('<section data-sources-mine></section>'):'');
}
/* Mail and news in nav3: C22's entries, the sender and the date over the subject; unread is bold (data-state), the open
   one aria-current. */
const msgList=rows=>{const t=at(S.focus);return `<div class="item-group" role="list">${rows.map(([id,from,date,subj,unread])=>`<a href="#" class="item" data-size="sm" role="listitem" data-act="open" data-id="${id}"${t&&t.d===id?' aria-current="page"':''}${unread?' data-state="unread"':''}><header><span>${from}</span><time>${date}</time></header><section><h4>${subj}</h4></section></a>`).join('')}</div>`;};
/* The views of modules (ADR-38): nav1 names them, nav2 holds their sections, nav3 the list of the section, drawn here
   from the data the module gives; its objects come as nodes of /api/state and open like any other. */
const modViews=()=>S.real&&window.UDModules?UDModules.views():[];
const modView=v=>modViews().some(x=>x.id===v);
const modSections=()=>window.UDModules?UDModules.sections(S.view).map(x=>[x.id,esc(x.name),x.icon||'list',x.act?1:0]):[];
/* An entry a module m lists: an object as a node of /api/state, or an action. */
function modRow(m,e){
  if(e.node){const k=keyOf(e.node.id),id=D[k]?k:addNode(e.node);return listRow(id,D[id].i||TYPE[D[id].t][0],D[id].n);}
  return `<li><div><span data-toggle aria-hidden="true"></span><button type="button" data-act="modact" data-id="${esc(m)}" data-name="${esc(e.act||'')}" data-arg="${esc(e.arg||'')}">${icon(e.icon||'plus')}<span>${esc(e.name||'')}</span></button></div></li>`;
}
/* The groups of Resources: those of the core (in the real app only what is real and not empty) and those modules fill
   (M-14). The section shown is the chosen one where it is among them, else the first. */
const resGroups=()=>[...RES.filter(g=>!S.real||g.real&&g.rows.length),
  ...(S.real&&window.UDModules?UDModules.groups().map(g=>({id:g.id,n:esc(g.name),i:g.icon,module:g.module,entries:g.rows})):[])];
const resGroup=gs=>gs.find(g=>g.id===S.sec.resources)||gs[0];
function modNav3(v){
  const secs=UDModules.sections(v),sec=S.sec[v]||(secs[0]&&secs[0].id),head=secs.find(x=>x.id===sec);
  const rows=UDModules.list(v,sec).map(e=>modRow(UDModules.view(v).module,e));
  return `<div id="tree">${head?colLabel(esc(head.name)):''}<ul class="workspace-tree">${rows.join('')}</ul>${rows.length?'':hint(TX.lists.nothingYet)}</div>`;
}
/* What a module opens (H.open): a key of the workspace, or the ID of an object; one not loaded yet opens by its address,
   as a hit of the search does. */
function openByID(id){
  const k=D[id]?id:SID[id];
  if(k&&D[k]){openDoc(k);render();return;}
  location.href='/o/'+String(id).split('/').map(encodeURIComponent).join('/');
}
/* A new object of a kind of a module, made in a collection through the API (ADR-38), opens at once. */
async function createModObject(kind,c){
  const parent=D[c]&&(D[c].sid||c);
  try{const r=await fetch('/api/objects',{...same,method:'POST',body:JSON.stringify({kind,title:TX.quick.newThing(TYPE[kind][1]),parent})});
    if(!r.ok)throw new Error(String(r.status));
    const node=await r.json(),id=addNode({...node,t:node.t||node.kind,n:node.n||node.title,owner:S.user.name,mine:true});
    D[c].kids.push(id);rebuildPlaces();openDoc(id);render();}
  catch(e){toast(e.message==='403'?TX.lists.mayNot:TX.lists.notMade);}
}
function nav3Html(){
  const v=S.view,sec=S.sec[v],N=TX.lists;
  if(v==='workspace') return `<div id="tree">${treeHtml()}</div>`;
  if(v==='search') return searchHtml();
  if(v==='favorites') return `<div id="tree">${colLabel(TX.fav.title)}${favList().length?`<ul class="workspace-tree">${favList().map(f=>`<li><div><span data-toggle aria-hidden="true"></span><button type="button" data-act="favopen" data-id="${f.id}" data-ctx="fav" data-ctxid="${f.id}" title="${favTitle(f)}">${icon(favIco(f))}<span>${favTitle(f)}</span></button><button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-act="favdel" data-id="${f.id}" aria-pressed="true" aria-label="${TX.fav.removeNamed(favTitle(f))}" title="${TX.fav.remove}">${icon('star')}</button></div></li>`).join('')}</ul>`:hint(TX.fav.empty)}</div>`;
  if(v==='recent') return viewedNav3();
  if(v==='rights') return window.UDRights?UDRights.nav3(sec,S.user):'';
  if(v==='profile'){const sec=S.sec.profile;return `<div>${sec==='acct'?accountHtml():PROFADM.some(x=>x[0]===sec)?adminHtml(sec):settingsHtml(sec)}</div>`;}
  if(timeReal(v)) return timeNav3(v);
  if(PRIVV.some(x=>x[0]===v)) return privNav3(v,sec);
  if(v==='files'){
    if(FS.on&&sec!=='ext')return filesNav3();
    if(sec==='ext') return `<div>${panel(`${ptitle(N.addSource)}<div class="item-group" role="list">${N.sources.map(x=>pitem('button','type="button" disabled',x[0],x[1],'')).join('')}</div>${hint(N.sourceHint)}`)}</div>`;
    const root=sec==='home'?'~':'',head=sec==='home'?N.myFilesYou:N.share;
    return `<div id="tree">${colLabel(head)}<ul class="workspace-tree">${listRow('dir:'+root,'folder',sec==='home'?N.allMine:N.allShare)}${FILEROWS[root].map(x=>diskRow(root,x)).join('')}</ul></div>`;}
  /* A view a module on brings beats what the mockup has under that name (News, Bookmarks). */
  if(modView(v))return modNav3(v);
  if(v==='bookmarks'){
    if(sec==='import') return `<div id="tree">${colLabel(N.importLabel)}<ul class="workspace-tree">${listRow('bm:import','down',N.fromBrowser)}</ul>${muted(N.importHint)}</div>`;
    const f=BM.find(x=>x.id===sec);return `<div id="tree">${colLabel(f.n)}<ul class="workspace-tree">${f.items.map((b,k)=>listRow(`bm:${f.id}/${k}`,'globe',b.n)).join('')}</ul></div>`;}
  if(v==='news'){
    if(sec==='sub') return `<div id="tree">${colLabel(N.subscribe)}<ul class="workspace-tree">${listRow('news:sub','plus',N.addFeed)}</ul></div>`;
    const t=at(S.focus),its=NEWS.filter(n=>sec==='all'||n.f===sec);return `<div id="tree">${colLabel(FEEDS.find(x=>x.id===sec).n)}${msgList(its.map(n=>['news:'+n.id,FEEDS.find(x=>x.id===n.f).n,n.date,n.h,n.unread]))}${hint(N.newsHint)}</div>`;}
  if(v==='resources'){const g=resGroup(resGroups());if(!g)return `<div id="tree">${hint(TX.lists.nothingYet)}</div>`;
    const rows=g.entries?g.entries.map(e=>modRow(g.module,e)):[listRow('res:'+g.id,'list',N.allOf(g.n)),...g.rows.map(r=>listRow(resTarget(g,r),g.i,r[0]))];
    return `<div id="tree">${colLabel(g.n)}<ul class="workspace-tree">${rows.join('')}</ul></div>`;}
  if(v==='mail'){const t=at(S.focus),ms=MAILS.filter(m=>m.box===sec);return `<div id="tree">${colLabel(sec)}${(ms.length?msgList(ms.map(m=>['mail:'+m.id,m.from,m.date,m.subj,m.unread])):hint(N.nothingHere))}${hint(N.mailHint)}</div>`;}
  return '';
}
/* A redraw replaces every element of the workspace. One that fell between the press and the release of the mouse took
   the pressed button away, and the click was lost: the browser sends it only where press and release met the same
   element (B-9). So while a button is held, a redraw that the pointer did not ask for (an answer of the server, a timer,
   the focus leaving a field) waits until the click is handled: the browser sends the click in the same task as the
   release, so the next turn of the timers comes after it. One asked for while a pointer event is handled (a grip or a
   tab being dragged, a click) draws at once. One held back draws once, with the state of then, and not at all where a
   redraw came in between. A touch needs none of this (the tap finds its element when it ends), but holding is harmless.
   Two more draw at once (follow-up of B-9): one asked for by a key, which the person pressed on purpose (Escape while a
   drag is held puts it back), and any after the click. The hold ends with the click of the mouse, not with the timer,
   which can come later than one turn: Escape right after a click, or right after a release elsewhere, drew nothing
   until the timer ran, and the selection or the dragged entry stayed on screen. Without a click (released elsewhere) the
   timer ends the hold. */
const HELD={on:false,later:false,timer:0};
const byUser=()=>{const e=window.event;return !!e&&/^(pointer|mouse|touch|drag|click|dblclick|auxclick|contextmenu|key)/.test(e.type);};
const heldDone=()=>{clearTimeout(HELD.timer);HELD.on=false;if(HELD.later){HELD.later=false;render();}};
addEventListener('pointerdown',e=>{if(!e.isPrimary)return;clearTimeout(HELD.timer);HELD.on=true;},true);
addEventListener('pointerup',e=>{if(!e.isPrimary||!HELD.on)return;clearTimeout(HELD.timer);HELD.timer=setTimeout(heldDone,0);},true);
/* The click of a mouse (detail counts the clicks; 0 is one from a key or a script) comes after the release in the same
   task: from here on nothing is held. A redraw held back still draws through the timer, after the click is handled. */
addEventListener('click',e=>{if(e.detail)HELD.on=false;},true);
addEventListener('pointercancel',()=>{if(HELD.on)heldDone();},true);
addEventListener('blur',()=>{if(HELD.on)heldDone();});
/* Menus and the keyboard (B-65): a menu opened by a key takes the focus at its first entry, the arrows walk through its
   entries, and Escape gives the focus back to what opened it (S.opener). A redraw keeps the entry that had the focus. */
const entriesOf=menu=>[...menu.querySelectorAll('[role^="menuitem"]')].filter(n=>!n.disabled);
const menuKey=menu=>(menu.closest('[data-win]')?.dataset.win||'')+'|'+menu.getAttribute('aria-label');
function entryAt(n){
  const menu=n&&n.matches&&n.matches('[role^="menuitem"]')&&n.closest('[role="menu"]');
  return menu?{menu:menuKey(menu),k:entriesOf(menu).indexOf(n)}:null;
}
function focusMenu(was){
  let n=null;
  if(S.focusMenu){const m=document.querySelector(S.focusMenu);n=m&&entriesOf(m)[0];S.focusMenu=null;}
  else if(was){const m=[...document.querySelectorAll('[role="menu"]')].find(x=>menuKey(x)===was.menu);n=m&&entriesOf(m)[was.k];}
  if(n)n.focus({preventScroll:true});
}
/* The buttons that open a menu, and where the menu then is. */
const OPENERS={menu:s=>s+' + [data-popover]',bmenu:s=>s+' + [data-popover]',hist:()=>'[data-menu="hist"]',tablist:()=>'[data-menu="tabs"]',winmenu:()=>'.context-menu',fly:s=>s+' + [data-popover]'};
/* The entry of a list that had the focus when its menu opened, named so that a redraw finds it again (B-69). */
function entryOpener(el){
  const b=el.closest('[data-act][data-id]');if(!b)return null;
  const nav=b.closest('.workspace-nav');
  return (nav?`.workspace-nav[aria-label="${nav.getAttribute('aria-label')}"] `:'')+`[data-act="${b.dataset.act}"][data-id="${CSS.escape(b.dataset.id)}"]`;
}
function render(){
  /* The app draws only with the state of the server; until then, or without it, nothing of the mockup (B-66). */
  if(!S.real&&!isMockup())return;
  if(HELD.on&&!byUser()){HELD.later=true;return;}
  HELD.later=false;
  if(S.booted)saveSettings();
  /* The editor of a page keeps the focus through a render; S.focusNext asks for it, at a block if it names one. */
  const ae=document.activeElement,ren=ae&&ae.dataset&&ae.dataset.ren!==undefined?{v:ae.value,a:ae.selectionStart,b:ae.selectionEnd}:null,want=S.focusNext,edFocus=Object.keys(EDS).find(k=>EDS[k].ed.hasFocus);S.focusNext=null;
  const onEntry=entryAt(ae);
  /* A drawer scrolls on its own (C22): a redraw keeps where it stood, or the field the reader was about to click moves
     away under the pointer (TestNetworkPlanSection under load, 2026-12-29). */
  const drawerAt=a=>(a.closest('[data-win]')?.dataset.win||'')+'|'+a.getAttribute('aria-label');
  const drawers=[...document.querySelectorAll('aside[data-drawer]')].filter(a=>a.scrollTop).map(a=>[drawerAt(a),a.scrollTop]);
  /* What is typed into a field marked data-keep comes through (T-180): its key is the attribute, else the id; every
     field that keeps needs one of its own. A field nobody changed takes what the redraw brings. Every choice of a form
     of the tab Rights keeps too, by its form and place in it: a choice falling back to the first entry would give a
     right to the wrong one. */
  const inForm=n=>{const f=n.tagName==='SELECT'&&n.form;return f&&f.dataset.rform?[f.dataset.rform,f.dataset.g,f.dataset.parent,f.dataset.kind,f.dataset.who,[...f.querySelectorAll('select')].indexOf(n)].join('|'):'';};
  const keyOf=n=>n.dataset.keep||n.id||inForm(n);
  const keeping=()=>[...document.querySelectorAll('[data-keep],#root form[data-rform] select')];
  const picked=n=>n.selectedIndex!==Math.max(0,[...n.options].findIndex(o=>o.defaultSelected));
  const kept=keeping().filter(keyOf).map(n=>{const box=n.type==='checkbox'||n.type==='radio',pick=n.tagName==='SELECT';
    return {k:keyOf(n),box,field:!box&&(n.tagName==='INPUT'||n.tagName==='TEXTAREA'),pick,v:box?n.checked:n.value,typed:box?n.checked!==n.defaultChecked:pick?picked(n):n.value!==n.defaultValue,f:n===ae,a:n.selectionStart,b:n.selectionEnd};});
  const root=document.documentElement,ph=phone();
  if(window.udSetTheme&&window.udTheme&&window.udTheme()!==S.theme)window.udSetTheme(S.theme);
  root.style.zoom=S.scale/100;
  /* No bar of its own: name, New and search sit above the columns, the tabs of each window in the same row beside them;
     where nav2 and nav3 are away (and on a phone) only New stays.
     The frame is C22's .workspace (T-12); data-behaviour="app" leaves its columns, grips and drawer to this script. */
  const wide=S.rail&&!ph;
  const bar0=`<header class="workspace-top">${wide?`<a class="brand" title="UnderDoc"><span class="brand-mark"><img class="size-full" src="${LOGO}" alt=""></span><span>UnderDoc</span></a>
    <form role="search"><input class="input" type="search" id="search" value="${esc(S.sq)}" placeholder="${TX.top.searchPlaceholder}" aria-label="${TX.top.search}" title="${TX.top.searchHint}"></form>`:''}
    <div class="popover"><button type="button" class="btn" data-variant="outline" data-size="icon-sm" data-act="newmenu" aria-haspopup="dialog" aria-expanded="${S.newAt==='bar'}" aria-label="${TX.top.newLabel}" title="${TX.top.newHint}">${icon('plus')}</button>${S.newAt==='bar'?newMenuHtml('bar'):''}</div>${solo()&&!ph?winBtn('outline'):''}</header>`;
  const n1=(v,n,i)=>navItem('view',v,n,i,S.view===v);
  const grip=(n,label,title)=>`<span data-grip="${n}" role="separator" aria-orientation="vertical" aria-label="${label}" tabindex="0" title="${title}"></span>`;
  const W1=TX.top,privs=S.mods.private||S.real?`<hr>${navLabel('lock',W1.private,W1.onlyYouSee)}${PRIVV.filter(x=>!S.real||S.timeOn||!['time','vac'].includes(x[0])).map(x=>n1(x[0],x[1],x[2])).join('')}`:'';
  const strip=`<nav class="workspace-nav" data-level="1" data-step="${ph?1:S.s1}" aria-label="Nav1"><div>${n1('workspace',W1.workspace,'panel')}${S.favs?n1('favorites',W1.favorites,'star'):''}${S.real&&S.favs&&S.recents!=='off'?n1('recent',W1.recent,'clock'):''}${!S.real||S.files?n1('files',W1.files,'hd'):''}${n1('resources',W1.resources,'db')}${S.real&&window.UDRights?n1('rights',W1.rights,'shield'):''}${modViews().map(x=>{const b=UDModules.badge(x.id);return navItem('view',x.id,esc(x.name)+(b?` <span class="badge" data-variant="secondary" data-count>${b}</span>`:''),x.icon,S.view===x.id,'',false,esc(x.name)+(b?`, ${b}`:''));}).join('')}${S.mods.news&&!S.real?n1('news',W1.news,'globe'):''}${S.mods.mail||S.real?n1('mail',W1.mail,'mail'):''}<hr>${n1('search',W1.search,'search')}<span data-fill></span>${privs}</div><footer><hr>
    <button type="button" class="workspace-item" data-act="view" data-id="profile"${S.view==='profile'?' aria-current="page"':''} title="${W1.profileHint}"><span class="avatar" data-size="sm"><span>${esc(S.user.initials)}</span></span><span>${W1.profile}</span></button></footer>${grip(1,W1.width1,W1.snaps)}</nav>`;
  /* On a phone the views of nav1 are the bar at the bottom, and the top row is the head of the screen (phone.js, T-105). */
  const vs=ph?UDPhone.views(strip):null,bar=ph?UDPhone.head(vs):bar0;
  const rail=S.rail?`<nav class="workspace-nav" data-level="2" data-step="${ph?1:S.s2}" aria-label="Nav2">${nav2Html()}${grip(2,W1.width2,W1.snaps)}</nav><nav class="workspace-nav" data-level="3" aria-label="Nav3">${nav3Html()}${grip(3,W1.width3,W1.drag)}</nav>`:'';
  /* A short message is C22's toast in its toaster; it hangs in the workspace like the menus. */
  const pops=`${S.toast?`<div class="toaster" data-align="center"><div class="toast" role="status" aria-atomic="true"><div class="toast-content"><section><h2>${esc(S.toast)}</h2></section></div></div></div>`:''}${ctxHtml()}${addPop()}${copyPop()}${waysHtml()}${udSearch.palHtml()}`;
  const toast0=document.querySelector('.workspace > .toaster');
  rendering=true;document.getElementById('root').innerHTML=`<div class="workspace" data-behaviour="app"${S.resizing?' data-resizing':''}${ph?` data-form="phone" data-screen="${UDPhone.screen()}"`:S.rail?'':' data-nav-hidden'}>${bar}${ph?'':strip}${rail}<div class="workspace-windows">${S.wins.map(winHtml).join('')}</div>${ph?UDPhone.bottom(vs):''}${pops}</div>`;
  /* A toast that stays through a render is the same node, so it does not come in again. */
  const toast1=document.querySelector('.workspace > .toaster');if(toast0&&toast1&&toast0.textContent===toast1.textContent)toast1.replaceWith(toast0);
  /* The width of nav3 is the block's custom property, set in the CSSOM (no style attribute under the CSP). */
  const wsEl=document.querySelector('.workspace');wsEl.style.setProperty('--workspace-nav3',S.w3+'px');
  mountEditors(edFocus,want);
  if(window.UDModules)UDModules.mounted(document,k=>D[k]);
  S.wins.forEach((w,i)=>{const t=at(i),e=document.querySelector(`[data-sc="${i}"]`);if(t&&e)e.scrollTop=t.top;applyFind(i);});
  udSearch.after();
  if(window.UnderDocTime)UnderDocTime.place();
  rendering=false;
  /* A name being written keeps its text and the focus through a render. */
  const rn=ren&&document.querySelector('[data-ren]');if(rn){rn.value=ren.v;rn.focus();rn.setSelectionRange(ren.a,ren.b);}
  /* So does a name being typed into a form of the files, and a button of the files reached by the keyboard keeps the
     focus: a redraw of anything else (a toast going, an upload ending) would otherwise put the first name back and drop
     the focus, and the typing or the Enter after it would go nowhere (2026-11-17). */
  kept.forEach(x=>{const n=keeping().find(m=>keyOf(m)===x.k);if(!n)return;if(x.field&&x.typed||x.pick&&x.typed&&[...n.options].some(o=>o.value===x.v&&!o.disabled))n.value=x.v;if(x.box&&x.typed)n.checked=x.v;
    if(x.f){n.focus({preventScroll:true});if(x.field&&x.a!==null)n.setSelectionRange(x.a,x.b);}});/* a number input has no selection */
  focusMenu(onEntry);
  const tr=document.getElementById('tree');if(tr)tr.scrollTop=S.treeTop;
  drawers.forEach(([k,top])=>{const a=[...document.querySelectorAll('aside[data-drawer]')].find(x=>drawerAt(x)===k);if(a)a.scrollTop=top;});
  /* A menu with no room below its heading opens above it. */
  /* A menu stays inside the window: at the edge it moves in, and a long one scrolls (2026-11-09). Its place lives in
     data-style, which is applied after a render, so a moved place is written there too. */
  const stay=(el,up)=>{if(!el)return;applyStyles(el);const z=S.scale/100,r=el.getBoundingClientRect(),cs=el.style;let x=parseFloat(cs.left),y=parseFloat(cs.top),moved=false;
    if(r.right>innerWidth-4&&!isNaN(x)){x=Math.max(0,x-(r.right-innerWidth+4)/z);moved=true;}
    if(r.bottom>innerHeight-4&&!isNaN(y)){y=up!==undefined?Math.max(4,up-r.height/z):Math.max(4,(innerHeight-4-r.height)/z);moved=true;}
    if(moved){el.dataset.style=(isNaN(x)?'':`left:${x}px;`)+(isNaN(y)?'':`top:${y}px`);el.style.cssText=el.dataset.style;}};
  document.querySelectorAll('.context-menu > [data-cm-panel],section[data-menu="quick"]').forEach(el=>stay(el));
  /* The menu of a handle opens below it, or above it where the window has no room below, so it stays inside the window
     as the right-click menus do (2026-11-10). */
  const bm=document.querySelector('.editor-handle > [data-popover]'),bh=bm&&bm.previousElementSibling;
  if(bm&&bh){const r=bm.getBoundingClientRect();if(r.bottom>innerHeight-4&&bh.getBoundingClientRect().top-r.height-6>=0)bm.dataset.side='top';}
  /* The menu New opens below its button, or above it where there is no room, and the field takes the typing at once. */
  const ap=document.querySelector('[data-menu="new"]');if(ap){stay(ap,S.addAt.up);filterCommand(ap,S.addQ);const f=ap.querySelector('[data-nfilter]');f.focus();f.setSelectionRange(f.value.length,f.value.length);}
  /* The page choice of a handle: the query and the choice come through a redraw; the field takes the focus when it opens
     and keeps it from then on. */
  const mv=document.querySelector('[data-menu="move"]');if(mv&&S.bmove){filterCommand(mv,S.bmove.q,S.bmove.at);const on=mv.querySelector('[role="menuitem"].active');if(on)on.scrollIntoView({block:'nearest'});
    if(S.bmove.fresh||ae&&ae.closest&&ae.closest('[data-menu="move"]')){const f=mv.querySelector('[data-mfilter]');f.focus({preventScroll:true});f.setSelectionRange(f.value.length,f.value.length);S.bmove.fresh=false;}}
  /* The places of Copy to keep inside the window and keep query, choice and focus through a redraw (T-214). */
  const cp=document.querySelector('[data-menu="copyto"]');if(cp&&S.copy){stay(cp);filterCommand(cp,S.copy.q,S.copy.at);const on=cp.querySelector('[role="menuitem"].active');if(on)on.scrollIntoView({block:'nearest'});
    if(S.copy.fresh||ae&&ae.closest&&ae.closest('[data-menu="copyto"]')){const f=cp.querySelector('[data-cfilter]');f.focus({preventScroll:true});f.setSelectionRange(f.value.length,f.value.length);S.copy.fresh=false;}}
  /* Every element of a page has its ID, and a speech bubble beside it holds its comments. */
  document.querySelectorAll('[data-art]').forEach(art=>{const i=+art.dataset.art,t=at(i);if(!t||!t.d||t.src||D[t.d].tool||D[t.d].folder)return;if(D[t.d].blocks){dbBubbles(art,i,t);return;}if(accOf(t.d)==='read'||fromSource(t.d))return;const doc=art.matches('article.typeset')?art:null;if(!doc)return;
    const cs=D[t.d].comments||[],n={p:0,h:0,t:0,l:0,c:0};
    doc.querySelectorAll('p,h2,h3,ul,ol,pre,.table-container').forEach(el=>{if(el.parentElement.closest('.editor-embed,[role=list],.table-container,ul,ol,[data-notes],[data-tools],.board,[data-facts],.alert,.empty,figure,dl')||el.matches('.text-muted-foreground')||el.closest('.editor-embed, [data-mod-body]'))return;
      const k=el.matches('.table-container')?'t':el.matches('h2,h3')?'h':el.matches('ul,ol')?'l':el.matches('pre')?'c':'p',id=k+(++n[k]),cnt=cs.filter(c=>c.b===id).length;
      const lab=k==='t'?TX.page.table([...el.querySelectorAll('th')].map(x=>x.textContent).join(', ')):el.textContent.trim().slice(0,60);
      const b=bubble(i,id,lab,cnt,cnt?TX.page.commentsOn(cnt):TX.page.comment);
      /* A table scrolls sideways in its container, which would cut the bubble off: its anchor is a wrapper. The anchor
         carries the focus of the open comments. */
      let anchor=el;
      if(el.matches('.table-container')){anchor=document.createElement('div');anchor.className='comment-anchor';el.before(anchor);anchor.append(el,b);}
      else{el.classList.add('comment-anchor');el.append(b);}
      if(t.cmt&&t.cb===id)commentFocus(anchor);});});
  syncTabs();
  syncLayout();
  loadStale();
  /* A table made in a page gets its ID right away. Its address can be pasted into another page, where it shows live. */
  document.querySelectorAll('[data-art]').forEach(art=>{const t=at(+art.dataset.art);if(!t||!t.d||t.src||D[t.d].tool||D[t.d].folder)return;
    if(D[t.d].blocks)return;
    (art.matches('article.typeset')?art:document.createElement('div')).querySelectorAll('table').forEach((tb,k)=>{if(tb.closest('.editor-embed, [data-mod-body]'))return;const own=tb.closest('[data-block]'),part=own?own.dataset.block:'t'+(k+1),b=document.createElement('button');b.type='button';b.className='btn';b.dataset.variant='ghost';b.dataset.size='xs';b.dataset.act='blocklink';b.dataset.id=t.d+'#'+part;b.title=TX.page.copyTable;b.innerHTML=icon('opennew')+'<span>#'+part+'</span>';(tb.closest('.table-container')||tb).before(b);});});
}
/* AI drawer on the right: it knows the document in the active window. */
const aiAnswer=()=>{const t=at(S.focus);return t&&t.d?TX.ai.aboutDoc(D[t.d].n):TX.ai.openFirst;};
/* The assistant is the window's drawer as in C22's views: what it is about, question and answer as bubbles in a log,
   prompts as small buttons, the field in an input group. */
function aiHtml(){
  const A=TX.ai,t=at(S.focus),about=t&&t.d?D[t.d].n:A.nothingOpen;
  return drawer(A.assistant,`${icon('ai')}${A.assistant}`,`<p class="text-muted-foreground text-sm">${A.about} <b>${esc(about)}</b></p>
    <div role="log" aria-label="${A.conversation}">${S.chat.map(m=>`<div class="bubble" data-align="end">${esc(m.q)}</div><div class="bubble" data-variant="outline">${m.a}</div>`).join('')||hint(A.ask)}</div>
    <div class="flex flex-wrap gap-1.5">${A.prompts.map(x=>pbtn(`data-act="aiask" data-id="${x}"`,x)).join('')}</div>
    <div class="input-group"><input class="input" data-aiq data-keep="aiq" placeholder="${A.field}" aria-label="${A.fieldAria}"></div>
    ${hint(A.settled)}`,'aid','');
}
function applyFind(i,scroll){
  const t=at(i);if(!t||!t.find)return;
  const root=document.querySelector(`[data-art="${i}"]`)||document.querySelector(`[data-sc="${i}"]`),out=document.querySelector(`[data-findc="${i}"]`);
  if(!root||!out)return;
  if(!t.q){out.textContent='';return;}
  const re=new RegExp(t.q.replace(/[.*+?^${}()|[\]\\]/g,'\\$&'),'gi'),nodes=[],tw=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);
  while(tw.nextNode())nodes.push(tw.currentNode);
  nodes.forEach(n=>{const s=n.nodeValue;re.lastIndex=0;if(!re.test(s))return;re.lastIndex=0;const f=document.createDocumentFragment();let last=0,m;
    while((m=re.exec(s))){f.append(s.slice(last,m.index));const k=document.createElement('mark');k.textContent=m[0];f.append(k);last=m.index+m[0].length;}
    f.append(s.slice(last));n.replaceWith(f);});
  const ms=[...root.querySelectorAll('mark')];
  if(!ms.length){out.textContent=TX.page.noHit;return;}
  t.cur=((t.cur%ms.length)+ms.length)%ms.length;
  /* The current hit is C22's mark[aria-current] (framed and bold). */
  ms[t.cur].setAttribute('aria-current','true');out.textContent=`${t.cur+1} of ${ms.length}`;
  if(scroll)ms[t.cur].scrollIntoView({block:'center'});
}
/* Every window has its own general tab, and a list opens into the active window. */
/* quiet: the settings of an entry show its document to change it, which is not a viewing (T-220). */
function openDoc(id,quiet){
  if(!quiet&&byUser())noteView(id);
  const w=S.wins[S.focus]||S.wins[0];let k=w.tabs.findIndex(t=>t.d===id);
  if(k<0){k=0;w.tabs[0]=newTab(id,true);w.hist=[id,...(w.hist||[]).filter(x=>x!==id)].slice(0,40);}
  w.a=k;if(id.startsWith('mail:'))MAILS.find(m=>'mail:'+m.id===id).unread=false;if(phone())S.rail=false;
  if(D[id]&&ownFacts(D[id]))delete D[id].facts;
  if(D[id]&&D[id].real&&!D[id].loaded)loadDoc(id);
  if(addressed(id)){const a=addressOf(id);if(location.pathname!==a)history.pushState({id},'',a);}
}
/* What has an address of its own: a document of the server, and a file of the view Files by its ID (/o/<id>), which a
   reload or a sent link opens again (T-154). */
const addressed=id=>!!D[id]&&(!!D[id].real||D[id].t==='file'&&/^[0-9a-z]{10}$/.test(D[id].sid||''));
/* What was opened here before and is not open as a tab of its own: up to 15, without the document shown (ADR-16).
   The history holds more (openDoc), so the ones left out do not shorten the list. */
const olderOf=w=>(w.hist||[]).filter(x=>D[x]&&x!==w.tabs[0].d&&!w.tabs.some((t,j)=>j>0&&t.d===x)).slice(0,15);
/* When the general tab gives up its document, the one opened before takes its place. */
function fallback(w){const g=w.tabs[0],n=olderOf(w)[0]||null;Object.assign(g,newTab(n,true));if(!n&&w.a===0&&w.tabs.length>1)w.a=1;}
function popGeneral(w){const g=w.tabs[0];w.hist=(w.hist||[]).filter(x=>x!==g.d);fallback(w);}
function take(w,k){const t=w.tabs[k];
  if(t.general){const c={...t,general:false,gear:false,fly:false};fallback(w);return c;}
  w.tabs.splice(k,1);if(w.a>k)w.a--;return t;}
function placeTab(i,k,to,p){
  const src=S.wins[i],dst=S.wins[to],t=take(src,k);
  p=Math.max(1,Math.min(p,dst.tabs.length));
  dst.tabs.splice(p,0,t);dst.a=p;S.focus=to;compact();
}
/* Dragging the general tab keeps its document as a tab where it lands, and the general tab stays, empty. */
function newColumn(i,k,pos){
  if(S.wins.length>=4)return;
  const t=take(S.wins[i],k),f={tabs:[newTab(null,true),t],a:1,hist:[]};
  S.wins.splice(pos,0,f);S.focus=pos;compact();S.focus=Math.max(0,S.wins.indexOf(f));
}
/* One rule everywhere: a click opens only this, a double click keeps it open, Ctrl and click selects. */
function onlyThis(id){const o={};C.forEach(c=>{if(S.pin[c.id])o[c.id]=true;});o[id]=true;S.open=o;}
function togglePin(id){if(S.pin[id]){S.pin[id]=false;S.open[id]=false;}else{S.pin[id]=true;S.open[id]=true;}}
/* The second click of a double click comes with a click count of 2. The list is drawn anew after the first click, so the browser's dblclick event may never arrive. */
/* New opens below its row: the head of nav2 or of the collection. */
function openNew(id,anchor){const z=S.scale/100,r=anchor?anchor.getBoundingClientRect():{left:0,top:0,bottom:0};S.addIn=id;S.addQ='';S.addAt={x:Math.round(r.left/z),y:Math.round(r.bottom/z)+2,up:Math.round(r.top/z)-2};}
function collClick(id,e){if(e.detail===2)togglePin(id);else if(e.detail<2)onlyThis(id);}
/* Ctrl and click adds an entry of nav2 or nav3 to a selection or takes it out, Shift and click takes the range from the
   last one; a selection stays in one list. Keeping a collection open is a double click or the right click. */
/* The columns of C22's workspace, by their level. */
const N1='nav.workspace-nav[data-level="1"]',N2='nav.workspace-nav[data-level="2"]',N3='nav.workspace-nav[data-level="3"]';
const SELECTABLE=`${N3} li > div[data-row],#clist > [data-favid],${N2} [data-secid]`;
const zoneOfEl=n=>n.closest(N3)?'n3':n.matches('[data-secid]')?'sec':'n2';
const idOfEl=n=>n.dataset.row||n.dataset.favid||n.dataset.secid;
const isSel=(z,id)=>!!S.sel&&!S.sel.soft&&S.sel.z===z&&S.sel.ids.includes(id);
/* The entry clicked last, or the document open in the window, counts as selected without showing it, so Ctrl and Shift
   add to it. */
function selectClick(el,e){
  const z=zoneOfEl(el),id=idOfEl(el);
  if(!S.sel||S.sel.z!==z){const t=at(S.focus),cur=z==='n3'&&t&&t.d&&elOf('row',t.d)?t.d:null;S.sel={z,ids:cur?[cur]:[],anchor:cur};}
  S.sel.soft=false;
  const all=[...document.querySelectorAll(SELECTABLE)].filter(n=>zoneOfEl(n)===z).map(idOfEl);
  if(e.shiftKey&&S.sel.anchor&&all.includes(S.sel.anchor)){const a=all.indexOf(S.sel.anchor),b=all.indexOf(id);S.sel.ids=all.slice(Math.min(a,b),Math.max(a,b)+1);}
  else{const k=S.sel.ids.indexOf(id);if(k<0)S.sel.ids.push(id);else S.sel.ids.splice(k,1);S.sel.anchor=id;}
  if(!S.sel.ids.length)S.sel=null;
}
function openTab(id){if(byUser())noteView(id);const w0=S.wins[S.focus];let k=w0.tabs.findIndex((x,j)=>j>0&&x.d===id);if(k<0){w0.tabs.push(newTab(id));k=w0.tabs.length-1;}w0.a=k;}
document.addEventListener('scroll',e=>{const x=e.target;if(!x.dataset)return;if(x.dataset.sc!==undefined){const t=at(+x.dataset.sc);if(t)t.top=x.scrollTop;}else if(x.id==='tree')S.treeTop=x.scrollTop;},true);
/* What floats over the workspace: menus (C22's context menu, command menu, the open popovers) and the ways dialog. A click
   inside one that hits no button leaves it open. */
const POPS='.context-menu,[data-menu],.dropdown-menu > [data-popover],.popover > [data-popover],[data-ways]';
document.addEventListener('click',e=>{
  if(noClick){noClick=false;e.stopPropagation();e.preventDefault();return;}
  /* A field, or a label round a checkbox, takes its click itself; a button inside a label still acts. */
  if(e.target.closest('input,select,label')&&!e.target.closest('label button[data-act]'))return;
  const pick=(e.ctrlKey||e.metaKey||e.shiftKey)&&!e.target.closest('[data-toggle],'+POPS)&&e.target.closest(SELECTABLE);
  if(pick){e.preventDefault();selectClick(pick,e);S.ctx=null;render();return;}
  if(S.sel&&!e.target.closest('.context-menu'))S.sel=null;
  /* A plain click on an entry is where a range starts: Shift and click then takes everything up to there. */
  const plain=!e.target.closest('[data-toggle],'+POPS)&&e.target.closest(SELECTABLE);
  if(plain)S.sel={z:zoneOfEl(plain),ids:[idOfEl(plain)],anchor:idOfEl(plain),soft:true};
  const b=e.target.closest('button[data-act],a[data-act]'),win=e.target.closest('[data-win]'),act=b&&b.dataset.act;
  /* Links of the frame that act (the head of a collection, tags, contents) do not navigate. */
  if(b&&b.tagName==='A')e.preventDefault();
  /* On a phone the dimmed screen round a sheet closes it. */
  if(e.target.closest(POPS)&&!b&&!(phone()&&e.target.matches('.context-menu')))return;
  let dirty=S.menu!==null||S.tmenu||S.hist!==null||S.tlist!==null||S.addIn!==null||S.ctx!==null||S.newAt!==null;
  const hadMenu=S.menu,hadT=S.tmenu,hadHist=S.hist,hadTl=S.tlist,hadAdd=S.addIn,hadNew=S.newAt,hadCtx=S.ctx&&S.ctx.kind,ctx0=S.ctx,hadAsk=S.trashAsk;
  if(hadAsk){S.trashAsk=null;dirty=true;}
  if(win&&+win.dataset.win!==S.focus){S.focus=+win.dataset.win;dirty=true;}
  const hadBm=S.bmenu;if(S.bmenu||S.copy)dirty=true;
  S.menu=null;S.tmenu=null;S.hist=null;S.tlist=null;S.addIn=null;S.ctx=null;S.newAt=null;S.bmenu=null;S.copy=null;
  if(!b){if(dirty)render();return;}
  const a=b.dataset,i=a.w!==undefined?+a.w:S.focus,w=S.wins[i],t=at(i),tk=a.t!==undefined?+a.t:w&&w.a;
  if(act!=='add')S.just=null;
  /* A click of the keyboard counts no clicks (B-65). */
  S.opener=null;
  if(!e.detail&&OPENERS[act]){S.opener=`[data-act="${act}"]`+['w','id'].map(k=>a[k]===undefined?'':`[data-${k}="${a[k]}"]`).join('');S.focusMenu=OPENERS[act](S.opener);}
  if(phone()&&UDPhone.act(act,a,b,e,ctx0))return;
  switch(act){
    case 'help':S.help=!S.help;break;
    /* What a module draws acts through its register (ADR-38). */
    case 'modact':if(window.UDModules)UDModules.act(a.id,a.name,a.arg);break;
    case 'addmod':S.addIn=null;createModObject(a.id,a.c);return;
    case 'first':S.first=!S.first;if(S.first){if(S.into==='qn')S.into=C[0].id;if(LATER.view.includes(S.view))S.view='workspace';S.aid=false;}break;
    case 'rail':S.rail=!S.rail;break;
    case 'view':if(a.id==='favorites'&&S.real)loadFavs();if((a.id==='recent'||a.id==='profile')&&S.real&&S.favs)loadViewed();if(S.view===a.id&&S.rail&&a.id!=='search'){S.rail=false;break;}if(a.id==='search'&&S.view!=='search')S.prev=S.view;if(S.view!==a.id)S.treeTop=0;S.view=a.id;S.rail=true;if(a.id==='search'){render();const f=document.getElementById('search');f.focus();f.setSelectionRange(f.value.length,f.value.length);return;}break;
    case 'sec':{const v=S.view;S.treeTop=0;
      /* Where a third column adds nothing, nav2 opens straight into the window. */
      const ad={cal:{import:'cal:import'},time:{export:'time:export'},vac:{plan:'vac:new'},bookmarks:{import:'bm:import'},news:{sub:'news:sub'}}[v];if(ad&&ad[a.id]){openDoc(ad[a.id]);break;}
      /* The archive of Files (T-34): shown or hidden below the roots, the roots load again. */
      if(v==='files'&&a.id==='farch'){S.showArch=!S.showArch;loadRoots();break;}
      if(v==='todo'&&a.id==='newlist'){const id='l'+(++S.newN);TL.push({id,n:TX.make.newList,i:'list',items:[]});todoDocs();S.sec.todo=id;S.so.todo[id]=true;break;}
      if(v==='notes'&&a.id==='newboard'){const id='b'+(++S.newN);D['nb:'+id]=boardDoc(TX.make.newBoard,[]);BOARDS.push({id,n:TX.make.newBoard,i:'note',doc:'nb:'+id});S.sec.notes=id;S.so.notes[id]=true;break;}
      /* Private lists open like collections: a click opens one and closes what is not kept open, a double click keeps it open or stops. */
      if(S.so[v]){const k=a.id,sp=S.spin[v]=S.spin[v]||{};
        if(e.detail===2){if(sp[k]){sp[k]=false;S.so[v][k]=false;}else{sp[k]=true;S.so[v][k]=true;}}
        else if(e.detail<2){const o={};for(const x in sp)if(sp[x])o[x]=true;o[k]=true;S.so[v]=o;}}
      S.sec[v]=a.id;break;}
    case 'tadd':{const l=TL.find(x=>x.id===a.id);l.items.push({t:TX.make.newTodo,done:false});todoDocs();openDoc(`ti:${l.id}/${l.items.length-1}`);break;}
    case 'priv':openDoc(a.id);break;
    case 'newmenu':{if(hadNew===(a.w!==undefined?i:'bar'))break;S.newAt=a.w!==undefined?i:'bar';if(a.w!==undefined)S.focus=i;render();const f=document.querySelector('[data-quick]');if(f)f.focus();return;}
    case 'newtpl':{const f=document.querySelector('[data-quick]'),v=f&&f.value.trim().split('\n')[0].slice(0,200),x=S.tpls.find(y=>y.id===a.id);
      if(D[S.into]&&D[S.into].db&&x)createPage(S.into,v||unesc(x.n),x.id);break;}
    case 'addtpl':{const x=S.tpls.find(y=>y.id===a.id);if(x&&D[a.c]&&D[a.c].db)createPage(a.c,unesc(x.n),x.id);break;}
    case 'settpl':saveTemplate(t.d,a.id==='offered');break;
    case 'newdoc':if(madeHere(S.into)){toast(madeHere(S.into)+'.');return;}openDoc(createIn(S.into,a.id,''));break;
    case 'into':S.into=a.id;S.newAt=hadNew;render();{const f=document.querySelector('[data-quick]');if(f)f.focus();}return;
    case 'addmenu2':{S.view='workspace';S.rail=true;S.open[a.id]=true;render();openNew(a.id,document.querySelector(`${N3} header[data-cdrop="${a.id}"]`));break;}
    case 'opentab':openTab(a.id);break;
    case 'opencol':noteView(a.id);S.wins.splice(S.focus+1,0,{tabs:[newTab(null,true),newTab(a.id)],a:1,hist:[]});S.focus++;break;
    case 'addchild':if(D[a.id].db){createPage(a.id,TX.make.newPage);break;}{const id='new'+(++S.newN),Q=TX.quick;D[id]={t:'page',n:TX.make.newPage,w:'slim',toc:'marker',tags:[],kids:[],path:Q.notSaved,by:Q.you,ch:Q.now,vis:TX.make.asParent,...none,stat:Q.stat,html:`<p class="text-muted-foreground text-sm">${TX.make.empty}</p>`};D[a.id].kids.unshift(id);S.tog[a.id]=true;rebuildPlaces();openDoc(id);S.just=id;break;}
    case 'copylink':S.toast=TX.make.linkCopied(D[a.id].n);setTimeout(()=>{S.toast='';render();},1600);break;
    case 'opengear':openDoc(a.id,true);at(S.focus).gear=true;break;
    case 'secup':case 'secdown':{const L=SORT[S.view],k=L.findIndex(x=>x.id===a.id),j=k+(act==='secup'?-1:1);if(k>=0&&j>=0&&j<L.length)[L[k],L[j]]=[L[j],L[k]];break;}
    case 'copen':onlyThis(a.id);break;
    case 'cpin':togglePin(a.id);break;
    case 'newcoll':{if(S.canCreate&&!a.id&&!S.canSpaces){toast(TX.msg.topOnly);break;}
      if(S.canCreate&&(!a.id||(D[a.id]&&D[a.id].real&&D[a.id].t==='coll'))){const par=a.id&&D[a.id]?a.id:'';
      /* At the top it is its maker's alone until shared: the dialog asks with whom (ADR-29, 2026-11-19). */
      if(!par&&window.UDRights){UDRights.create({title:freeName(TX.make.newCollection),url:'/api/collections',onMade:node=>placeCollection(node,'',false)});return;}
      createCollection(par,freeName(TX.make.newCollection));return;}const id='c'+(++S.newN),par=a.id&&D[a.id]?a.id:null;collDoc(id,freeName(TX.make.newCollection),[],'grid');
      if(par){D[par].kids.push(id);S.tog[par]=true;rebuildPlaces();onlyThis(COLL[id].id);}else{C.push(asTop({id,i:'grid'}));onlyThis(id);}
      rebuildPlaces();S.view='workspace';S.rail=true;S.just=id;renameHere(id);return;}
    /* At the top, nothing set means nobody else in the database (ADR-29, 2026-11-19) and edit in the made-up content;
       below, "as above" takes it from there. */
    case 'cacc':setAccess(a.c,a.id==='inherit'||a.id==='none'||(a.id==='edit'&&!D[a.c].db&&C.some(c=>c.id===a.c&&!c.alias))?'':a.id);return;
    case 'setacc':setAccess(t.d,a.id==='inherit'?'':a.id);return;
    case 'cmt':t.cmt=!t.cmt;t.cb=null;if(t.cmt){t.gear=false;if(D[t.d].blocks)loadComments(t.d);}break;
    case 'cmtreply':case 'cmtedit':case 'cmtres':case 'cmtdel':cmtAct(act,t,i,a.id);return;
    case 'cblk':t.cmt=true;t.gear=false;t.cb=a.id;t.cbl=a.l||a.id;render();{const f=document.querySelector(`[data-addcmt="${i}"]`);if(f)f.focus();}return;
    case 'blocklink':S.toast=TX.make.tableLink(a.id);setTimeout(()=>{S.toast='';render();},2600);break;
    case 'secclose':S.so[S.view][a.id]=false;if(S.spin[S.view])S.spin[S.view][a.id]=false;break;
    case 'aid':S.aid=!S.aid;break;
    case 'aiask':S.chat.push({q:a.id,a:aiAnswer()});break;
    case 'focus':S.focus=+a.id;break;
    case 'fdir':case 'fshow':case 'fopen':case 'fnewdir':case 'fup':case 'frestore':case 'fcheck':case 'ftrash':if(!filesAct(act,a))return;break;
    case 'fatt':moveAttachment(a.id,a.att);break;
    case 'acheck':fsend('/api/pages/'+encodeURIComponent(D[a.id].sid)+'/attachments/'+encodeURIComponent(a.att)+'/check','POST').then(()=>{toast(TX.msg.checked);loadAttachments(a.id);}).catch(e=>toast(e.message));break;
    case 'sambanew':case 'sambadel':case 'sambadomain':sambaAct(act);return;
    case 'tog':S.tog[a.id]=!kidsOpen(a.id);break;
    case 'open':{const d=D[a.id],fold=d.t==='folder'||d.t==='dir'||d.kids.length>0;
      /* A click opens the object, whatever it is. A double click, or the arrow, opens or closes its children in nav3. */
      if(e.detail===2){if(fold&&b.closest(`${N3} li > div`))S.tog[a.id]=!kidsOpen(a.id);break;}
      openDoc(a.id);break;}
    case 'coll':collClick(a.id,e);break;
    case 'favopen':case 'recentopen':openFavorite(a.id);break;
    case 'recentclear':changeViewed('DELETE');return;
    case 'fav':{const sid=starId(a.id);if(sid)toggleFav(sid,favMeta(a.id));break;}
    case 'favdel':toggleFav(a.id);break;
    case 'favfile':toggleFav(a.id,{title:a.name||'',kind:'file',area:'files'});break;
    case 'collhead':S.open[a.id]=false;S.pin[a.id]=false;break;
    case 'n2line':case 'n2space':{const id=decoId(),k=C.findIndex(c=>c.id===a.id);decoDoc(id,act==='n2line'?'line':'space');C.splice(k<0?C.length:k+1,0,asTop({id,i:'grid'}));break;}
    case 'linefirst':case 'spacefirst':addDivider(act.startsWith('line')?'line':'space',a.id,'');break;
    case 'lineafter':case 'spaceafter':addDivider(act.startsWith('line')?'line':'space',contOf(a.id),a.id);break;
    case 'decodel':removeDivider(a.id);break;
    case 'delobj':if(!ctx0||!ctx0.ask){S.ctx={...ctx0,ask:true};loadUses(a.id);break;}deleteObject(a.id);break;
    case 'trash':openDoc('trash:');loadTrash();break;
    case 'problems':openDoc('problems:');loadProblems();break;
    case 'trrestore':restoreTrash(a.id);break;
    case 'way':setWay(+a.k,a.way);break;
    case 'waysgo':endWays(true);break;
    case 'waysno':endWays(false);break;
    case 'restoreremoved':removedAct(a.id,'restore');break;
    case 'edselcopy':case 'edselembed':case 'edselvalue':{const e=t&&EDS[t.d];if(!e)return;
      if(act==='edselvalue'){const n=document.querySelector(`[data-edvalname="${t.d}"]`),name=n?n.value.trim():'';if(!name){toast(TX.msg.nameValue);if(n)n.focus();return;}markOrCopy(e,true,name);return;}
      markOrCopy(e,act==='edselembed');return;}
    case 'keepcopy':removedAct(a.id,'copy',a.page);break;
    case 'trpurge':if(hadAsk!==a.id){S.trashAsk=a.id;break;}purgeTrash(a.id);break;
    case 'trempty':if(hadAsk!=='all'){S.trashAsk='all';break;}emptyTrash();break;
    case 'winmenu':{if(hadCtx==='win')break;const z=S.scale/100,r=b.getBoundingClientRect();S.ctx={kind:'win',x:Math.round(r.left/z),y:Math.round(r.bottom/z)+2};break;}
    case 'dupl':copyTo([a.id],contOf(a.id)||'',a.id);break;
    /* Copy to (T-214): the choice of places takes the place of the menu. */
    case 'copyto':S.copy={id:a.id,q:'',at:'',fresh:true,x:ctx0?ctx0.x:8,y:ctx0?ctx0.y:8};break;
    case 'copygo':copyInto(a.id,a.to);break;
    case 'export':if(D[a.id]&&D[a.id].db)location.href='/api/objects/'+encodeURIComponent(D[a.id].sid)+'/export';break;
    case 'exportmd':if(D[a.id]&&D[a.id].db)location.href='/api/objects/'+encodeURIComponent(D[a.id].sid)+'/export?format=markdown';break;
    case 'importtable':if(D[a.id]&&D[a.id].db&&window.UDExchange)UDExchange.importAsk(a.id,D[a.id].sid);break;
    case 'importzip':if(D[a.id]&&D[a.id].db&&window.UDExchange)UDExchange.importZip(a.id,D[a.id].sid);break;
    case 'pdf':if(D[a.id]&&D[a.id].db)location.href='/api/pages/'+encodeURIComponent(D[a.id].sid)+'/pdf';break;
    case 'folderpdf':if(D[a.id]&&D[a.id].db)location.href='/api/objects/'+encodeURIComponent(D[a.id].sid)+'/pdf';break;
    case 'tokind':convertKind(a.id,a.k);break;
    case 'show':if(!aliasOf(a.id))C.push(asAlias(a.id));break;
    case 'unshow':{const k=C.findIndex(c=>c.alias&&c.id===a.id);if(k>=0)C.splice(k,1);delete S.pin[a.id];delete S.open[a.id];break;}
    case 'sortaz':case 'sortza':sortKids(a.id,act==='sortaz'?1:-1);break;
    case 'selopen':if(S.sel){if(S.sel.z==='n2')S.sel.ids.forEach(x=>{if(!isDeco(x))S.open[x]=true;});else S.sel.ids.forEach(openAsTab);}S.sel=null;break;
    case 'selpin':if(S.sel)S.sel.ids.forEach(x=>{if(!isDeco(x)){S.pin[x]=true;S.open[x]=true;}});S.sel=null;break;
    case 'selclear':S.sel=null;break;
    /* Settings and name open the overview of the collection, where they are, ready to rename. */
    case 'cgear':{openDoc(a.id,true);render();const f=document.getElementById('cname');if(f){f.focus();f.select();}return;}
    case 'addmenu':if(hadAdd!==a.id)openNew(a.id,b.closest('header')||b);break;
    case 'lineend':case 'spaceend':{const k=D[a.id].kids;addDivider(act==='lineend'?'line':'space',a.id,k[k.length-1]||'');break;}
    case 'add':if(a.id==='page'&&D[a.c]&&D[a.c].db){S.addIn=null;createPage(a.c,TX.make.newPage);break;}
      if(a.id==='folder'&&D[a.c]&&D[a.c].db){S.addIn=null;createFolder(a.c,freeName(TX.make.newFolder));break;}{const id='new'+(++S.newN),k=a.id,Q=TX.quick;D[id]={t:k,n:Q.newThing(TYPE[k][1]),w:'slim',toc:'marker',tags:[],kids:[],path:Q.notSaved,by:Q.you,ch:Q.now,vis:Q.asColl,...none,stat:'empty',html:`<p class="text-muted-foreground text-sm">${Q.empty}</p>`};C.find(c=>c.id===a.c).top.push(id);rebuildPlaces();openDoc(id);S.just=id;break;}
    case 's1':S.s1=+a.id;break;
    case 's2':S.s2=+a.id;break;
    case 'w3reset':S.w3=W3;break;
    case 'theme':S.theme=a.id;break;
    case 'lang':UDI18n.set(a.id);break;
    case 'openedit':S.openEdit=a.id==='true';break;
    case 'scale':S.scale=+a.id===0?100:Math.min(150,Math.max(70,S.scale+ +a.id));break;
    case 'mod':S.mods[a.id]=!S.mods[a.id];break;
    case 'strat':S.strat=a.id;break;
    case 'ai':S.ai=!S.ai;break;
    case 'filters':S.filters=!S.filters;break;
    case 'recent':S.sq=a.id;break;
    case 'ftag':{const g=esc(a.tag);S.ftags=S.ftags.includes(g)?S.ftags.filter(x=>x!==g):[...S.ftags,g];break;}
    case 'tagdel':{const id=t.d,d=D[id];saveTags(id,d.tags.filter(x=>x!==a.tag).map(unesc));return;}
    case 'tagsearch':if(S.view!=='search')S.prev=S.view;S.view='search';S.rail=true;S.sq='';S.ftype='';S.ftags=[esc(a.tag)];S.filters=true;if(udSearch.real())udSearch.tag(a.tag);break;
    case 'sel':if(w.a!==tk&&w.tabs[tk])noteView(w.tabs[tk].d);w.a=tk;S.focus=i;break;
    case 'keep':{const c=take(w,0);w.tabs.push(c);w.a=w.tabs.length-1;break;}
    case 'close':if(w.tabs[tk].general)popGeneral(w);else{w.tabs.splice(tk,1);if(w.a>=tk&&w.a>0)w.a--;}compact();break;
    case 'menu':S.menu=hadMenu===i?null:i;break;
    case 'dup':{const s0=w.tabs[tk];w.tabs.splice(tk+1,0,{...s0,general:false,gear:false,fly:false});w.a=tk+1;break;}
    case 'move':placeTab(i,tk,+a.id,Infinity);break;
    case 'newwin':newColumn(i,tk,+a.id);break;
    case 'closeothers':closeWhere(i,j=>j===tk);break;
    case 'closeright':closeWhere(i,j=>j<=tk);break;
    case 'closeleft':closeWhere(i,j=>j>=tk);break;
    case 'closeall':closeWhere(i,()=>false);break;
    case 'closewin':S.wins.splice(i,1);if(!S.wins.length)S.wins=[{tabs:[newTab(null,true)],a:0,hist:[]}];S.focus=Math.min(Math.max(0,i-1),S.wins.length-1);break;
    case 'copypath':copyPath(w.tabs[tk].d);break;
    case 'hist':case 'tablist':{const z=S.scale/100,r=b.getBoundingClientRect();S.menuAt={x:Math.round(r.left/z),y:Math.round(r.bottom/z)+2};
      if(act==='hist')S.hist=hadHist===i?null:i;else S.tlist=hadTl===i?null:i;break;}
    case 'split':S.wins.splice(i+1,0,{tabs:[newTab(null,true),{...t,general:false,gear:false,fly:false}],a:1,hist:[]});S.focus=i+1;break;
    case 'rights':if(window.UDRights&&D[a.id]&&D[a.id].db)UDRights.open(D[a.id].sid,D[a.id].n);return;
    case 'showarch':S.showArch=!S.showArch;if(S.showArch)loadArchive();else hideArchive();render();return;
    case 'archive':if(D[a.id]&&D[a.id].db)setArchived(a.id,true);return;
    case 'unarchive':if(D[a.id]&&D[a.id].db)setArchived(a.id,false);return;
    case 'farchive':case 'funarchive':{const on=a.act==='farchive',r=FS.roots.find(x=>x.id===a.id);if(!r)return;if(on&&!window.confirm(TA.ask(esc(r.n))))return;
      fsend('/api/objects/'+encodeURIComponent(r.id)+'/archive','PUT',{archived:on}).then(()=>{toast(on?TA.done:TA.back);loadRoots();}).catch(e=>toast(e.message||TA.failed));return;}
    case 'gear':t.gear=!t.gear;if(t.gear){t.cmt=false;if(D[t.d].blocks)loadVersions(t.d);}break;
    case 'edit':setEdit(t,!editing(t));t.src=false;if(editing(t))S.focusNext={d:t.d};break;
    case 'edfmt':{const e=EDS[t.d];if(e)e.ed.format(a.k);return;}
    /* Passwords in the text (ADR-7, secrets.js): asked for in a dialog, kept sealed, and the reference goes where the cursor is. */
    case 'edsecret':{const e=EDS[t.d];if(e&&window.UDSecrets)UDSecrets.make(D[t.d].sid).then(ref=>{if(ref&&EDS[t.d]===e)e.ed.insert(ref);});return;}
    case 'secrets':if(window.UDSecrets)UDSecrets.open(D[a.id].sid,D[a.id].n);return;
    case 'edtable':{const e=EDS[t.d];if(e&&!e.ed.table(a.k))toast(a.k==='rowDelete'?TX.msg.headerRow:a.k==='colDelete'?TX.msg.lastColumn:TX.msg.notInTable);return;}
    case 'edmove':{const e=EDS[t.d];if(e)e.ed.moveBlock(a.id,a.k);break;}
    case 'eddel':{const e=EDS[t.d];if(e)e.ed.deleteBlock(a.id);break;}
    case 'balign':alignBlock(t.d,a.id,a.k);break;
    case 'edcopy':{const text=S.edNote&&S.edNote[t.d];if(text)(navigator.clipboard?navigator.clipboard.writeText(text):Promise.reject()).then(()=>toast(TX.msg.onClipboard),()=>toast(TX.msg.noClipboard));return;}
    case 'ednote':if(S.edNote)delete S.edNote[t.d];break;
    case 'bcmt':commentOn(t.d,a.id);return;
    case 'bmenu':if(!(hadBm&&hadBm.w===i&&hadBm.id===a.id))S.bmenu={w:i,id:a.id};S.bmove=null;break;
    case 'bmoveto':S.bmenu={w:i,id:a.id};S.bmove={w:i,id:a.id,q:'',at:'',fresh:true};break;
    case 'bmoveback':S.bmenu={w:i,id:a.id};S.bmove=null;render();{const n=document.querySelector(`[data-act="bmoveto"][data-w="${i}"][data-id="${a.id}"]`);if(n)n.focus();}return;
    /* The menu is closed by now, and drawn so: a second Enter or click cannot send a second move. */
    case 'bmovego':S.bmove=null;moveToPage(i,t.d,a.id,a.to);break;
    case 'blkedit':setEdit(t,true);t.src=false;S.focusNext={d:t.d,id:a.id};break;
    case 'blkaddr':{const addr=location.origin+'/o/'+encodeURIComponent(D[t.d].sid)+'#'+a.id;
      (navigator.clipboard?navigator.clipboard.writeText(addr):Promise.reject()).then(()=>toast(TX.msg.addressCopied),()=>toast(addr));return;}
    case 'src':t.src=!t.src;t.top=0;if(t.src)setEdit(t,false);break;
    case 'find':t.find=!t.find;if(t.find){render();const f=document.querySelector(`[data-findq="${i}"]`);if(f)f.focus();return;}break;
    case 'findnav':t.cur+=+a.id;render();{const c=document.querySelector(`[data-sc="${i}"] mark[aria-current]`);if(c)c.scrollIntoView({block:'center'});}return;
    case 'fly':t.fly=!t.fly;break;
    case 'jump':t.fly=false;t.at=a.id;render();{const x=document.getElementById(a.id);if(x)x.scrollIntoView({block:'start'});}return;
    case 'settoc':saveView(t.d,'toc','contents',a.id);break;
    case 'setw':if(D[t.d].db&&!mayTag(t.d)){if(a.id===D[t.d].w)delete S.tryW[t.d];else S.tryW[t.d]=a.id;}else{delete S.tryW[t.d];saveView(t.d,'w','width',a.id);}break;
    case 'slide':D[t.d].cur=+a.id;break;
    case 'clock':S.clock=!S.clock;break;
  }
  render();
},true);
function refreshHits(){const r=document.getElementById('sres');if(r)r.innerHTML=resultsHtml();}
document.addEventListener('input',e=>{
  if(e.target.dataset&&e.target.dataset.nfilter!==undefined){S.addQ=e.target.value;filterCommand(e.target.closest('[data-menu]'),S.addQ);return;}
  if(e.target.dataset&&e.target.dataset.mfilter!==undefined){if(S.bmove){S.bmove.q=e.target.value;const m=e.target.closest('[data-menu]');filterCommand(m,S.bmove.q);const on=m.querySelector('[role="menuitem"].active');S.bmove.at=on?on.dataset.to:'';}return;}
  if(e.target.dataset&&e.target.dataset.cfilter!==undefined){if(S.copy){S.copy.q=e.target.value;const m=e.target.closest('[data-menu]');filterCommand(m,S.copy.q);const on=m.querySelector('[role="menuitem"].active');S.copy.at=on?on.dataset.to:'';}return;}
  const x=e.target;
  if(x.id==='search'){S.sq=x.value;searchServer();if(S.view!=='search'){S.prev=S.view;S.view='search';S.rail=true;render();const f=document.getElementById('search');f.focus();f.setSelectionRange(f.value.length,f.value.length);}else refreshHits();}
  if(x.id==='cq'){S.cq=x.value;render();const f=document.getElementById('cq');if(f){f.focus();f.setSelectionRange(f.value.length,f.value.length);}}
  if(x.dataset.findq!==undefined){const i=+x.dataset.findq,t=at(i);t.q=x.value;t.cur=0;render();const f=document.querySelector(`[data-findq="${i}"]`);if(f){f.focus();f.setSelectionRange(f.value.length,f.value.length);}}
});
let rendering=false;
/* The search field of the top row sits in C22's form[role=search]; Enter is handled with the keys, nothing is sent. */
document.addEventListener('submit',e=>{if(e.target.matches('form[role="search"]'))e.preventDefault();});
document.addEventListener('focusout',e=>{const x=e.target;if(!rendering&&x.dataset&&x.dataset.ren!==undefined)renameDone(x);});
document.addEventListener('change',e=>{
  const x=e.target;
  if(x.dataset.viewedSwitch!==undefined){changeViewed('PUT',{off:!x.checked});return;}
  /* A to-do is ticked by its checkbox: one of a private list (tick), or of the to-do list in a window (todo). */
  if(x.type==='checkbox'&&(x.dataset.act==='tick'||x.dataset.act==='todo')){
    if(x.dataset.act==='tick')TL.find(l=>l.id===x.dataset.l).items[+x.dataset.id].done=x.checked;
    else{const w=x.closest('[data-win]'),t=at(w?+w.dataset.win:S.focus);if(t&&D[t.d].items)D[t.d].items[+x.dataset.id].done=x.checked;}
    render();return;}
  if(x.dataset.edtype!==undefined){const e=EDS[x.dataset.edtype];if(e)e.ed.turnInto(x.value);return;}
  if(x.dataset.wmaster!==undefined){if(x.value)setWay(+x.dataset.wmaster,'master',x.value);return;}
  if(x.dataset.wsame!==undefined&&S.ways){S.ways.same=x.checked;const f=S.ways.items[0];if(x.checked&&f.way)setWay(0,f.way,f.master);else render();return;}
  if(x.id==='limit'){S.limit=Math.max(0,+x.value||0);S.tog={};render();}
  if(x.id==='stype'){S.ftype=x.value;render();}
  /* A redraw that removes the field while it is edited fires a change too: not the person's, and no draw inside a draw. */
  if(x.dataset.cname!==undefined&&!rendering){nameDone(x);render();}
});
document.addEventListener('contextmenu',e=>{const tb=e.target.closest&&e.target.closest('.workspace-tab[data-dw]');
  if(tb){e.preventDefault();const i=+tb.dataset.dw,z=S.scale/100,r=tb.getBoundingClientRect();S.ctx=null;S.copy=null;S.menu=null;S.newAt=null;S.hist=null;S.tlist=null;S.focus=i;S.tmenu={w:i,t:+tb.dataset.dt,x:Math.round(r.left/z),y:Math.round(r.bottom/z)+2};
    /* From the menu key, not the right button: the menu takes the focus (B-65). */
    S.opener=e.button===2?null:`.workspace-tab[data-dw="${i}"][data-dt="${tb.dataset.dt}"] > [role="tab"]`;if(S.opener)S.focusMenu='[data-menu="tab"]';render();return;}
  const el=e.target.closest?e.target:null;if(!el)return;
  /* From the menu key, not the right button, the menu of an entry takes the focus and Escape gives it back (B-69). */
  const back=e.button===2?null:entryOpener(el);
  const z=S.scale/100,at0=(kind,id,more={})=>{e.preventDefault();S.opener=back;if(back)S.focusMenu='.context-menu [data-cm-panel]';S.copy=null;S.menu=null;S.newAt=null;S.hist=null;S.tlist=null;S.tmenu=null;S.ctx={kind,id,x:Math.round(Math.min(e.clientX/z,innerWidth/z-250)),y:Math.round(Math.min(e.clientY/z,innerHeight/z-240)),...more};
    /* Without a pointer the menu opens at the entry. */
    if(back&&!e.clientX&&!e.clientY){const r=el.getBoundingClientRect();S.ctx.x=Math.round(r.left/z);S.ctx.y=Math.round(Math.min(r.bottom/z+2,innerHeight/z-240));}
    render();};
  const sl=S.sel&&!S.sel.soft&&S.sel.ids.length>1&&el.closest('[aria-selected="true"]');if(sl)return at0('sel',null);
  const fv=el.closest('[data-ctx="fav"]');if(fv)return at0('fav',fv.dataset.ctxid);
  /* A file of the view Files: its menu offers the star (T-219). */
  const fr=S.favs&&el.closest('[data-frow]');if(fr){const x=Object.values(FS.dirs).flatMap(d=>d.entries).find(n=>n.id===fr.dataset.frow);if(x&&x.t==='file')return at0('frow',x.id,{label:esc(x.n)});}
  const cl=el.closest('[data-ctx="coll"]');if(cl)return at0('coll',cl.dataset.ctxid,{n3:!!cl.closest(N3)});
  const dc=el.closest('[data-ctx="deco"]');if(dc)return at0('deco',dc.dataset.ctxid);
  const rw=el.closest('[data-row]');if(rw)return at0('row',rw.dataset.row);
  const op=el.closest(`${N3} :is(li > div, label.item) [data-act="open"]`);if(op&&D[op.dataset.id])return at0('row',op.dataset.id);
  const sh=el.closest(`${N3} [data-sechead]`);if(sh)return at0('sec',sh.dataset.sechead,{label:sh.textContent.trim(),sort:false});
  const sc=el.closest(`${N2} [data-act="sec"]`);if(sc)return at0('sec',sc.dataset.id,{label:sc.textContent.trim(),sort:!!sc.dataset.secid});
  const vw=el.closest(`${N1} [data-act="view"]`);if(vw)return at0('view',vw.dataset.id,{label:vw.textContent.trim()});
  /* A right click on the free part of nav2 or nav3 offers what can be made there. */
  const MK=TX.make;if(el.closest(N2)){const acts=S.view==='workspace'?[['newcoll',MK.newCollection],['n2line',MK.line],['n2space',MK.space],...(S.canCreate?[['-'],['problems',MK.problems],['trash',MK.trash]]:[['-'],['problems',MK.problems]])]:SECTIONS[S.view]?SECTIONS[S.view]().filter(x=>x[3]).map(x=>['sec:'+x[0],x[1]]):[];if(acts.length)return at0('free',null,{acts});}
  if(el.closest(N3)&&S.view==='workspace'){const acts=[...C.filter(c=>S.open[c.id]&&accOf(c.id)==='edit').map(c=>['addmenu2:'+c.id,MK.newIn(c.n)]),['newcoll',MK.newCollection]];return at0('free',null,{acts});}
});
/* A middle click closes a tab, a double click on the empty part of the tab row opens New, as in code editors. */
document.addEventListener('auxclick',e=>{const op=e.button===1&&e.target.closest&&e.target.closest(`${N3} [data-act="open"]`);if(op&&D[op.dataset.id]){e.preventDefault();openAsTab(op.dataset.id);render();return;}
  const tb=e.button===1&&e.target.closest&&e.target.closest('.workspace-tab[data-dw]');if(!tb)return;e.preventDefault();const i=+tb.dataset.dw,k=+tb.dataset.dt,w=S.wins[i];
  if(w.tabs[k].general)popGeneral(w);else{w.tabs.splice(k,1);if(w.a>=k&&w.a>0)w.a--;}compact();render();});
document.addEventListener('dblclick',e=>{const r=e.target.closest&&e.target.closest('.workspace-tabs');if(!r||e.target.closest('.workspace-tab,button'))return;const i=+r.closest('[data-win]').dataset.win,z=S.scale/100;S.newPos={x:Math.round(e.clientX/z),y:Math.round(r.getBoundingClientRect().bottom/z)+2};S.focus=i;S.newAt=i;render();const f=document.querySelector('[data-quick]');if(f)f.focus();});
/* The buttons of the bar and of the handles keep the focus and the selection in the editor. */
document.addEventListener('mousedown',e=>{if(e.target.closest&&e.target.closest('.editor-bar button'))e.preventDefault();});
document.addEventListener('keydown',e=>{
  const x=e.target;
  /* Without a workspace there is nothing a key acts on (B-66). */
  if(!S.real&&!isMockup())return;
  if(cmtKey(x,e))return;
  if(x.dataset&&x.dataset.grip&&(e.key==='ArrowLeft'||e.key==='ArrowRight')){const n=x.dataset.grip,dir=e.key==='ArrowLeft'?-1:1;if(n==='3')S.w3=clampW3(S.w3+dir*20);else{const k='s'+n;S[k]=Math.min(3,Math.max(0,S[k]+dir));}render();const g=document.querySelector(`[data-grip="${n}"]`);if(g)g.focus();e.preventDefault();return;}
  if(e.key==='/'&&!x.closest('input,select,textarea,[contenteditable]')){e.preventDefault();if(!document.getElementById('search')){S.view='search';S.rail=true;render();}document.getElementById('search').focus();return;}
  if(x.dataset&&x.dataset.nfilter!==undefined&&['ArrowDown','ArrowUp','Enter'].includes(e.key)){e.preventDefault();if(e.key==='Enter'){const n=document.querySelector('[data-menu="new"] [role="menuitem"].active')||[...document.querySelectorAll('[data-menu="new"] [role="menuitem"]')].find(n=>n.getAttribute('aria-hidden')!=='true'&&!n.disabled);if(n)n.click();}else stepCommand(x.closest('[data-menu]'),e.key==='ArrowDown'?1:-1);return;}
  /* In the page choice Enter takes the chosen page only: a block never moves to a page nobody picked. */
  if(x.dataset&&x.dataset.mfilter!==undefined&&['ArrowDown','ArrowUp','Enter'].includes(e.key)){e.preventDefault();const m=x.closest('[data-menu]');if(e.key==='Enter'){const n=m.querySelector('[role="menuitem"].active');if(n)n.click();}else{const n=stepCommand(m,e.key==='ArrowDown'?1:-1);if(n&&S.bmove)S.bmove.at=n.dataset.to;}return;}
  /* In the places of Copy to, as in the page choice, Enter takes the chosen one only; Escape closes them. */
  if(x.dataset&&x.dataset.cfilter!==undefined&&['ArrowDown','ArrowUp','Enter'].includes(e.key)){e.preventDefault();const m=x.closest('[data-menu]');if(e.key==='Enter'){const n=m.querySelector('[role="menuitem"].active');if(n)n.click();}else{const n=stepCommand(m,e.key==='ArrowDown'?1:-1);if(n&&S.copy)S.copy.at=n.dataset.to;}return;}
  if(e.key==='Escape'&&S.copy){const id=S.copy.id;e.preventDefault();S.copy=null;render();const n=document.querySelector(`[aria-label=Nav3] [data-row="${id}"] button:not([data-toggle]),[data-act="coll"][data-id="${id}"]`);if(n)n.focus();return;}
  /* Escape closes the menu of a handle, and the grip takes the focus back; a cursor in the text, as while writing, stays
     where it is (B-64). */
  if(e.key==='Escape'&&S.bmenu){const {w,id}=S.bmenu,back=x===document.body||x.closest('.editor-handle');e.preventDefault();S.bmenu=null;S.bmove=null;S.opener=null;render();const g=back&&document.querySelector(`.editor-handle > button[data-w="${w}"][data-id="${id}"]`);if(g)g.focus();return;}
  if(x.dataset&&x.dataset.cname!==undefined&&e.key==='Enter'){e.preventDefault();if(nameDone(x))render();return;}
  if(x.dataset&&x.dataset.ren!==undefined&&(e.key==='Enter'||e.key==='Escape')){e.preventDefault();if(e.key==='Escape')x.value=x.defaultValue;x.blur();return;}
  if(e.key==='Escape'&&S.ways){endWays(false);return;}
  if(['ArrowDown','ArrowUp','Home','End'].includes(e.key)&&entryAt(x)){e.preventDefault();const all=entriesOf(x.closest('[role="menu"]')),k=all.indexOf(x);all[{ArrowDown:(k+1)%all.length,ArrowUp:(k+all.length-1)%all.length,Home:0,End:all.length-1}[e.key]].focus();return;}
  /* Escape closes whatever menu is open: also the dots (S.menu) and the sections of a document (a tab's fly). */
  if(e.key==='Escape'&&(S.newAt!==null||S.ctx||S.addIn||S.tmenu||S.menu!==null||S.hist!==null||S.tlist!==null||S.wins.some(w=>w.tabs.some(t=>t.fly)))){S.newAt=null;S.ctx=null;S.addIn=null;S.tmenu=null;S.menu=null;S.hist=null;S.tlist=null;S.wins.forEach(w=>w.tabs.forEach(t=>{t.fly=false;}));const back=S.opener;S.opener=null;render();if(back)document.querySelector(back)?.focus();return;}
  if(e.key==='Escape'&&S.sel&&!S.sel.soft&&!drag){S.sel=null;render();return;}
  if(e.key!=='Enter')return;
  if(x.dataset.quick!==undefined){const v=x.value.trim();if(!v)return;if(keepTyped(v))render();return;}
  if(x.dataset.aiq!==undefined){const v=x.value.trim();if(!v)return;S.chat.push({q:v,a:aiAnswer()});x.value='';render();const n=document.querySelector('[data-aiq]');if(n)n.focus();return;}
  if(x.id==='search'&&udSearch.real()){const h=udSearch.first();if(h)udSearch.openHit(h.id,h.anchor,h.heading,h.snippet,S.sq);return;}
  if(x.id==='search'){const h=hitsWithServer();if(h&&h.length){openDoc(h[0]);render();const f=document.getElementById('search');if(f)f.focus();}}
  if(x.dataset.addtag!==undefined&&x.dataset.cname===undefined){const v=x.value.trim().toLowerCase().replace(/^#/,''),id=at(+x.dataset.addtag).d,d=D[id];
    if(keptTags(d)){if(v&&!d.tags.includes(esc(v))){const typed=x.value,keep=x.dataset.keep;x.value='';
      /* A tag that was not taken stays in the input, to be mended. */
      saveTags(id,[...d.tags.map(unesc),v]).then(ok=>{const n=!ok&&document.querySelector(`[data-keep="${keep}"]`);if(n&&!n.value)n.value=typed;});}return;}
    if(v&&!d.tags.includes(esc(v))){x.value='';d.tags.push(esc(v));}render();}
  if(x.dataset.desc!==undefined){const id=at(+x.dataset.desc).d;if(D[id]&&D[id].db)saveDescription(id,x.value.trim());return;}
  if(x.dataset.addcmt!==undefined){const v=x.value.trim(),d=D[at(+x.dataset.addcmt).d];const tt=at(+x.dataset.addcmt);if(v&&tt.cb)(d.comments=d.comments||[]).push({b:tt.cb,l:tt.cbl,who:'A. Keller',when:'now',t:v});x.value='';render();const n=document.querySelector('[data-addcmt]');if(n)n.focus();return;}
  if(x.dataset.addnote!==undefined&&D[at(S.focus).d].blocks){const v=x.value.trim();if(v){x.value='';addCard(at(S.focus).d,v);}return;}
  if(x.dataset.addnote!==undefined){const v=x.value.trim(),d=D[at(S.focus).d];if(v)d.notes.unshift({h:'',b:v});x.value='';render();const n=document.querySelector('[data-addnote]');if(n)n.focus();}
  if(x.dataset.findq!==undefined){const i=+x.dataset.findq,t=at(i);t.cur++;render();const c=document.querySelector(`[data-sc="${i}"] mark[aria-current]`);if(c)c.scrollIntoView({block:'center'});const f=document.querySelector(`[data-findq="${i}"]`);if(f)f.focus();}
});
/* Dragging runs on pointer events: it starts anywhere on the item, also on its text, and the whole row counts as the target. */
let drag=null,noClick=false;
const clampW3=v=>Math.min(640,Math.max(180,Math.round(v)));
/* Where a dragged tab or entry would land in a window: one of C22's drop zones of .workspace-main, shown with its word. */
function markZone(win,kind,word){document.querySelectorAll('.workspace-main > [data-drop-zone]').forEach(n=>{n.hidden=true;});
  const z=win&&win.querySelector(`.workspace-main > [data-drop-zone="${kind}"]`);if(z){z.textContent=word;z.hidden=false;}}
const clearMarks=()=>markZone(null);
function startGrip(g,e){
  const n=g.dataset.grip,z=S.scale/100,x0=e.clientX,w0=n==='3'?S.w3:STAGES[S['s'+n]];
  const move=m=>{const want=w0+(m.clientX-x0)/z;
    if(n==='3'){S.w3=clampW3(want);document.querySelector('.workspace').style.setProperty('--workspace-nav3',S.w3+'px');return;}
    let best=0;STAGES.forEach((w,k)=>{if(Math.abs(w-want)<Math.abs(STAGES[best]-want))best=k;});
    if(best!==S['s'+n]){S['s'+n]=best;render();}};
  const up=()=>{removeEventListener('pointermove',move);removeEventListener('pointerup',up);S.resizing=false;render();};
  S.resizing=true;document.querySelector('.workspace').setAttribute('data-resizing','');addEventListener('pointermove',move);addEventListener('pointerup',up);e.preventDefault();
}
document.addEventListener('pointerdown',e=>{
  noClick=false;
  if(e.button!==0||!e.target.closest)return;
  const g=e.target.closest('[data-grip]');
  if(g){startGrip(g,e);return;}
  if(e.pointerType==='touch'||e.target.closest('.workspace-tab > button:not([role="tab"]),[data-toggle],header .btn,'+POPS+',input,textarea,select'))return;
  const tab=e.target.closest('.workspace-tab[data-dw]');
  if(tab)drag={kind:'tab',src:tab,w:+tab.dataset.dw,t:+tab.dataset.dt,label:tab.querySelector('[role="tab"] span').textContent};
  if(drag){drag.x0=e.clientX;drag.y0=e.clientY;drag.on=false;drag.to=null;}
});
/* Tabs snap: the window comes from the pointer's x, the row has a tolerance around it, and the tab takes its place while dragging. */
function winAt(e){
  return [...document.querySelectorAll('[data-win]')].find(w=>{const r=w.getBoundingClientRect();return e.clientX>=r.left&&e.clientX<r.right&&e.clientY>=r.top-24&&e.clientY<=r.bottom;});
}
function tabTarget(e){
  const w=winAt(e);if(!w)return null;
  const i=+w.dataset.win,row=w.querySelector('.workspace-tabs'),rr=row.getBoundingClientRect();
  if(e.clientY<=rr.bottom+10){
    const tabs=[...row.querySelectorAll('.workspace-tab:not([data-general]):not([data-drop="slot"])')].filter(n=>!(+n.dataset.dw===drag.w&&+n.dataset.dt===drag.t));
    /* The general tab stays while it is dragged, so its slot adds width. Measure as if the slot were not there, or it pushes its own target away. */
    const slot=drag.src.hasAttribute('data-general')&&row.querySelector('#slot'),sw=slot?slot.getBoundingClientRect().width+2:0;
    let seq=tabs.findIndex(n=>{const r=n.getBoundingClientRect(),sh=slot&&(slot.compareDocumentPosition(n)&Node.DOCUMENT_POSITION_FOLLOWING)?sw:0;return e.clientX<r.left-sh+r.width/2;});
    if(seq<0)seq=tabs.length;
    return {type:'row',i,seq,idx:seq+1,row,before:tabs[seq]||null};
  }
  const r=w.getBoundingClientRect(),band=r.width*.3;
  if(S.wins.length<4){if(e.clientX<r.left+band)return {type:'new',pos:i,node:w,zone:'start',word:TX.make.newColumn};if(e.clientX>r.right-band)return {type:'new',pos:i+1,node:w,zone:'end',word:TX.make.newColumn};}
  return i===drag.w?null:{type:'win',i,node:w,zone:'here',word:TX.make.moveHere};
}
function showSlot(t){
  let s=document.getElementById('slot');
  if(!t||t.type!=='row'){if(s)s.remove();return false;}
  if(!s){s=drag.src.cloneNode(true);s.id='slot';s.style.display='';s.removeAttribute('data-general');s.removeAttribute('data-stack');s.dataset.drop='slot';s.removeAttribute('data-dw');s.removeAttribute('data-dt');}
  const box=t.row.querySelector('[role="tablist"]');
  if(t.before)box.insertBefore(s,t.before);else box.append(s);
  return true;
}
const within=(id,a)=>{for(let x=a;x;x=PARENT[x])if(x===id)return true;return false;};
/* Where a drop puts the entry: the container it goes into. An object of the database goes only into the database, where
   one may edit, and made-up content stays made up. */
function dropCont(t){return t.type==='coll'?t.c:t.type==='into'?t.id:t.type==='nav2'?'':contOf(t.id);}
/* Within its place an entry is reordered by whoever may edit; to another place it goes only with the role manage on it
   (ADR-29), so the gap does not open there for whoever may only edit. */
function fits(id,t){const c=dropCont(t);if(!D[id].db)return c===''||!D[c]||!D[c].db;if(c!==(contOf(id)||'')&&!isOwner(id))return false;if(c==='')return D[id].t==='coll';return !!D[c]&&!!D[c].db&&accOf(c)==='edit'&&!isDeco(c);}
/* Dragging an entry of nav2 or nav3 is C22's (app-workspace-drag.js, approved here on 2026-11-09): it carries the entry
   through the list as it looks when held, up and down between entries, onto one after waiting, deeper to the right. What
   may go where, and what a drop does, is decided here. The entries selected along with it go too; on a collection in
   nav2 an entry goes into it, on a window it opens there as tabs, and with Ctrl held at the drop it is copied. */
const selOf=kind=>kind==='row'?'n3':kind==='fav'?'n2':'sec';
const elOf=(kind,id)=>document.querySelector(kind==='row'?`${N3} [data-row="${id}"]`:kind==='fav'?`#clist [data-favid="${id}"]`:`${N2} [data-secid="${id}"]`);
const kindOfEl=n=>n.matches('[data-row]')?'row':n.matches('[data-favid]')?'fav':'sec';
function depthOf(n){let k=-1;for(let x=n.parentElement;x&&x.id!=='tree';x=x.parentElement)if(x.matches('ul'))k++;return k;}
/* May every dragged entry go into container c? */
function mayInto(d,c,head){
  if(accOf(c)==='read')return false;const probe=head?{type:'coll',c}:{type:'into',id:c};
  /* Private notes stand at the top, never inside another collection. */
  return d.ids.every(x=>fits(x,probe)&&!D[x].private&&!(d.kind==='fav'&&(c===x||aliasOf(x)||(COLL[c]&&COLL[c].id===x)))&&!(d.kind==='row'&&within(x,c)));
}
const DRAG={
  scale:()=>S.scale/100,
  strip:['data-row','data-favid','data-secid'],
  pick(e){
    if(!e.target.closest||e.target.closest('[data-toggle],header .btn,'+POPS+',input,textarea,select,[data-grip]'))return null;
    const el=e.target.closest('[data-row],[data-favid],[data-secid]');if(!el||el.closest('.dropgap'))return null;
    const kind=kindOfEl(el),id=el.dataset.row||el.dataset.favid||el.dataset.secid;
    if(kind==='row'&&contAcc(id)==='read')return null;
    /* An entry of a selection takes the others along, in the order of the list; in nav3 one below another selected one
       goes with that one anyway, and what may only be read stays. */
    const many=S.sel&&S.sel.z===selOf(kind)&&S.sel.ids.includes(id)?S.sel.ids.filter(x=>elOf(kind,x)&&(kind!=='row'||contAcc(x)!=='read')):[id];
    const ids=kind==='row'?many.filter(x=>!many.some(y=>y!==x&&within(y,PARENT[x]))):many;
    ids.sort((a,b)=>elOf(kind,a).compareDocumentPosition(elOf(kind,b))&Node.DOCUMENT_POSITION_FOLLOWING?-1:1);
    return {kind,id,ids,view:S.view,els:ids.map(x=>elOf(kind,x)),el};
  },
  again(d){const el=elOf(d.kind,d.id);return el?{el,els:d.ids.map(x=>elOf(d.kind,x)).filter(Boolean)}:null;},
  hideOf:el=>el.matches('[data-row]')?el.closest('li'):el,
  home:d=>selOf(d.kind),
  depthOf,
  zones(d){
    const z=S.scale/100,out=[],n2=document.querySelector(N2),list=document.getElementById('clist');
    if(list&&d.kind!=='sec')out.push({key:'n2',box:n2,scroll:list,flat:true,rows:[...list.querySelectorAll(':scope>[data-favid]')].map(n=>({el:n,id:n.dataset.favid,hold:!isDeco(n.dataset.favid)}))});
    if(d.kind==='sec'&&n2)out.push({key:'sec',box:n2,scroll:n2.querySelector(':scope>div')||n2,flat:true,rows:[...n2.querySelectorAll('[data-secid]')].map(n=>({el:n,id:n.dataset.secid}))});
    const tr=document.getElementById('tree'),top=tr&&tr.querySelector('ul.workspace-tree');
    if(top&&(d.kind==='row'||(d.kind==='fav'&&!d.ids.some(x=>isDeco(x)||aliasOf(x))))){
      const p=document.createElement('ul');top.append(p);const indent=parseFloat(getComputedStyle(p).paddingLeft)*z;p.remove();
      out.push({key:'n3',box:tr.closest(N3),scroll:tr,flat:false,base:top.getBoundingClientRect().left,indent,
        rows:[...tr.querySelectorAll('header[data-cdrop],li > div[data-row]')].filter(n=>!n.closest('.dropgap')).map(n=>n.matches('header')?{el:n,id:n.dataset.cdrop,head:true,depth:-1,hold:true}:{el:n,id:n.dataset.row,depth:depthOf(n),hold:!isDeco(n.dataset.row)})});
    }
    return out;
  },
  /* In nav2 an entry that is not a collection can only go into one: at once, wherever on it. */
  ontoOnly:(d,z)=>z.key==='n2'&&d.kind==='row'&&!d.ids.every(x=>D[x].t==='coll'),
  waits:z=>z.key!=='sec',
  accept(d,z,at){markZone(null);
    if(at.onto){const c=at.onto.id;if(!mayInto(d,c,at.onto.head))return null;const kids=D[c].kids.filter(x=>!d.ids.includes(x));return {p:c,after:kids[kids.length-1]||''};}
    const after=at.after?at.after.id:'';
    if(z.key==='sec')return {after};
    if(z.key==='n2')return d.ids.every(x=>d.kind==='fav'||fits(x,{type:'nav2'}))?{root:true,after}:null;
    return mayInto(d,at.parent.id,at.parent.head)?{p:at.parent.id,after}:null;
  },
  outside(d,e){const win=d.kind==='sec'||d.ids.some(isDeco)?null:winAt(e);markZone(win,'here',TX.make.openHere);return win?{win:+win.dataset.win,node:win}:null;},
  drop(d,t,e){d.copy=!!(e&&(e.ctrlKey||e.metaKey));applyDrop(d,t);},
  end(){render();}
};
/* Tabs stay this app's own: a label at the pointer, and the tab takes its place in a row or a new window. */
addEventListener('pointermove',e=>{
  if(!drag)return;
  const z=S.scale/100;
  if(!drag.on){if(Math.hypot(e.clientX-drag.x0,e.clientY-drag.y0)<6)return;drag.on=true;document.body.classList.add('dragging');
    /* The label at the pointer is C22's badge; the general tab stays where it is while it is dragged. */
    const g=document.createElement('div');g.id='ghost';g.className='badge pointer-events-none fixed z-50 shadow-md';g.dataset.variant='secondary';g.textContent=drag.label;document.body.append(g);if(!drag.src.hasAttribute('data-general'))drag.src.style.display='none';}
  const g=document.getElementById('ghost');
  g.style.left=(e.clientX/z+12)+'px';g.style.top=(e.clientY/z+12)+'px';
  drag.to=tabTarget(e);clearMarks();const t=drag.to;
  g.style.display=showSlot(t)?'none':'';
  if(t&&t.node)markZone(t.node,t.zone,t.word);
});
function parentList(id){return PARENT[id]?D[PARENT[id]].kids:COLL[id]?COLL[id].top:C.find(c=>c.id===id)?[]:[];}
/* A drop takes the entries where they are held, in their order, or copies them there with Ctrl. In the database the
   server moves them too, one after the other, and if it refuses, the lists go back. */
function applyDrop(d,t=d.to){
  if(!t)return;
  if(d.kind==='tab'){
    if(t.type==='row'){if(t.i!==d.w||t.idx!==d.t)placeTab(d.w,d.t,t.i,t.idx);else{S.wins[d.w].a=d.t;S.focus=d.w;}}
    else if(t.type==='new')newColumn(d.w,d.t,t.pos);
    else placeTab(d.w,d.t,t.i,Infinity);return;}
  const ids=d.ids;
  if(t.win!==undefined){S.focus=t.win;ids.forEach(openAsTab);return;}
  const w=t.zone.key;
  if(w==='sec'){const L=SORT[d.view],ms=ids.map(id=>L.splice(L.findIndex(x=>x.id===id),1)[0]);L.splice(t.after?L.findIndex(x=>x.id===t.after)+1:0,0,...ms);return;}
  if(d.copy){copyTo(ids.filter(x=>!isDeco(x)||D[x].db),t.root?'':t.p,t.after);return;}
  /* Where this view shows each entry, before it moves here (B-15): its parent, or for an entry at the top of a collection
     (PARENT null) the collection, or nothing for a collection at the top of the workspace. */
  const seen=Object.fromEntries(ids.map(id=>{const p=PARENT[id]??(COLL[id]&&COLL[id].id);return [id,p&&D[p]?D[p].sid:''];}));
  const dest=t.root?C:D[t.p].kids,froms=ids.map(id=>d.kind==='fav'?C:parentList(id)),snap=[...new Set([C,dest,...froms])].map(l=>[l,l.slice()]);
  const ms=ids.map((id,i)=>{if(d.kind==='fav')return C.splice(C.findIndex(c=>c.id===id),1)[0];froms[i].splice(froms[i].indexOf(id),1);return null;});
  if(t.root)C.splice(t.after?C.findIndex(c=>c.id===t.after)+1:0,0,...ids.map((id,i)=>{if(ms[i])return ms[i];S.open[id]=true;return asTop({id,i:D[id].i||'grid'});}));
  else{ids.forEach((id,i)=>{if(ms[i]){delete S.open[id];delete S.pin[id];}});dest.splice(t.after?dest.indexOf(t.after)+1:0,0,...ids);S.tog[t.p]=true;S.just=d.id;}
  rebuildPlaces();
  /* nav2 keeps its order in the browser; only a move into or out of a collection reaches the server. */
  if(d.kind==='fav'&&t.root)return;
  const moves=ids.filter(id=>D[id].db).map(id=>[id,t.root?'':t.p,t.root?'':(ids.indexOf(id)?ids[ids.indexOf(id)-1]:t.after),seen[id]]);
  moveAll(moves,()=>{snap.forEach(([l,c])=>{l.length=0;l.push(...c);});rebuildPlaces();render();});
}
function openAsTab(id){if(!D[id]||isDeco(id))return;openTab(id);if(D[id].real&&!D[id].loaded)loadDoc(id);}
addEventListener('pointerup',e=>{
  if(!drag)return;const d=drag;drag=null;
  if(!d.on)return;
  noClick=true;setTimeout(()=>{noClick=false;},60);
  document.body.classList.remove('dragging');const g=document.getElementById('ghost');if(g)g.remove();clearMarks();
  applyDrop(d);render();
});
addEventListener('keydown',e=>{if(e.key==='Escape'&&drag){const g=document.getElementById('ghost');if(g)g.remove();const on=drag.on;drag=null;document.body.classList.remove('dragging');clearMarks();if(on)render();}});
/* Documents that need the helpers above */
const fill=o=>{const def={w:'slim',toc:'marker',tags:[],kids:[],vis:DM.onlyYou,...none};for(const k in def)if(!(k in o))o[k]=def[k];return o;};
/* i18n:mock */
const WEEK=[['Mon','07:58','16:40','0:30','8:12'],['Tue','08:05','17:02','0:30','8:27'],['Wed','08:00','16:15','0:30','7:45'],['Thu','08:10','15:56','0:30','7:16']];
D['priv:time']=fill({t:'time',n:DM.thisWeek,w:'wide',path:DM.notAFilePrivate,place:'Private › Time',by:'you',ch:'today',stat:DM.weekStat,
  get html(){return `<p><button type="button" class="btn" data-variant="outline" data-act="clock" aria-pressed="${S.clock}">${icon('clock')}${S.clock?DM.clockOut:DM.clockIn}</button></p>${tableHtml(DM.timeCols,WEEK)}`;}});
/* i18n:mock */
D['priv:vac']=fill({t:'vacation',n:'Vacation 2026',w:'wide',path:'not a file, private',place:'Private › Vacation',by:'you',ch:'Oct 30',stat:'7 days left',
  html:`<p>30 days this year: 18 taken, 5 planned, 7 left.</p>${tableHtml(['From','To','Days','State'],[['Mar 02','Mar 13','10','✓ taken'],['Jul 20','Jul 27','8','✓ taken'],['Nov 24','Nov 28','5','△ planned']])}`});
function todoDocs(){TL.forEach(l=>{
  D['tl:'+l.id]=fill({t:'todo',n:l.n,path:'not a file, private',place:'To-do',by:'you',ch:'today',
    get stat(){return DM.done(l.items.filter(x=>x.done).length,l.items.length);},
    view:true,get html(){return l.items.length?`<div class="item-group" role="list">${l.items.map((x,k)=>todoItem(x,k,'tick',` data-l="${l.id}"`)).join('')}</div>`:`<p class="text-muted-foreground text-sm">${DM.emptyList}</p>`;}});
  l.items.forEach((x,k)=>{D[`ti:${l.id}/${k}`]=fill({t:'todo',n:x.t,path:DM.notAFilePrivate,place:'To-do › '+l.n,by:'you',ch:'today',get stat(){return x.done?DM.isDone:DM.isOpen;},
    get html(){return `<dl><dt>${DM.due}</dt><dd>${x.due||'–'}</dd><dt>${DM.list}</dt><dd>${esc(l.n)}</dd></dl><div class="item-group" role="list">${todoItem({t:x.t,done:x.done},k,'tick',` data-l="${l.id}"`)}</div>`;}});});
});}
todoDocs();
/* The month is C22's sheet (table.month-sheet): November 2026 starts on a Sunday; today is the 7th, days outside the
   month are empty, an entry is a small in its day. */
const calGrid=cs=>{const ev={};cs.forEach(c=>Object.entries(c.ev).forEach(([d,n])=>(ev[d]=ev[d]||[]).push(n)));
  const cells=[...Array(6).fill(0),...Array.from({length:30},(_,k)=>k+1)];while(cells.length%7)cells.push(0);
  const day=(n,k)=>{const we=k%7>4?' data-weekend':'';return n?`<td${n===7?' aria-current="date"':''}${we}><span>${n}</span>${(ev[n]||[]).map(x=>`<small>${x}</small>`).join('')}</td>`:'<td data-outside></td>';};
  return `<table class="month-sheet"><caption class="sr-only">${DM.month}</caption><thead><tr>${DM.weekdays.map(x=>`<th scope="col" abbr="${x}">${x.slice(0,3)}</th>`).join('')}</tr></thead><tbody>${Array.from({length:cells.length/7},(_,r)=>`<tr>${cells.slice(r*7,r*7+7).map((n,k)=>day(n,k)).join('')}</tr>`).join('')}</tbody></table>`;};
[['all',DM.allCalendars,CALS],...CALS.map(c=>[c.id,c.n,[c]])].forEach(([id,n,cs])=>{D['cal:'+id]=fill({t:'cal',n:n+', '+DM.month,w:'wide',path:DM.notAFilePrivate,place:DM.calendar,by:'you',ch:'today',stat:DM.entries(cs.reduce((a,c)=>a+Object.keys(c.ev).length,0)),view:true,html:calGrid(cs)+`<p class="text-muted-foreground mt-3 text-sm">${DM.sharedCals}</p>`});});
CALS.forEach(c=>Object.entries(c.ev).forEach(([d,n])=>{D[`ev:${c.id}/${d}`]=fill({t:'cal',n,path:DM.notAFilePrivate,place:DM.calendar+' › '+c.n,by:'you',ch:'today',stat:DM.oneEntry,html:`<dl><dt>${DM.when}</dt><dd>${DM.novDay(d)}</dd><dt>${DM.calendar}</dt><dd>${c.n}</dd></dl>`});}));
D['cal:import']=fill({t:'cal',n:DM.importCal,w:'wide',path:DM.notAFile,place:DM.calendar+' › Import',by:'you',ch:'now',stat:DM.nothing,html:`<div class="empty border" data-dropzone><header><figure>${icon('down')}</figure><h2>${DM.dropCal}</h2></header><section><button type="button" class="btn" data-variant="outline" disabled>${DM.chooseFile}</button></section></div><p><input class="input" disabled placeholder="${DM.calUrlHint}" aria-label="${DM.calUrl}"></p><p class="text-muted-foreground text-sm">${DM.calNote}</p>`});
/* i18n:mock */
D['time:last']=fill({t:'time',n:'Last week',w:'wide',path:'not a file, private',place:'Time',by:'you',ch:'Nov 01',stat:'38:35',html:tableHtml(['Day','In','Out','Break','Hours'],[['Mon','08:00','16:30','0:30','8:00'],['Tue','07:55','16:30','0:30','8:05'],['Wed','08:00','17:00','0:30','8:30'],['Thu','08:10','16:30','0:30','7:50'],['Fri','08:00','14:40','0:30','6:10']])});
/* i18n:mock */
D['time:oct']=fill({t:'time',n:'October',w:'wide',path:'not a file, private',place:'Time',by:'you',ch:'Nov 01',stat:'157:35',html:tableHtml(['Week','Hours'],[['40','39:10'],['41','40:05'],['42','38:20'],['43','40:00']])});
/* i18n:mock */
D['time:export']=fill({t:'time',n:'Export the records',path:'not a file',place:'Time',by:'you',ch:'now',stat:'later',html:'<p class="text-muted-foreground text-sm">As a table, for a chosen period. Whether records feed anything official needs its own look first (M-24).</p>'});
/* i18n:mock */
D['vac:27']=fill({t:'vacation',n:'Vacation 2027',w:'wide',path:'not a file, private',place:'Vacation',by:'you',ch:'now',stat:'30 days left',html:'<p>30 days, none planned yet.</p>'});
/* i18n:mock */
D['vac:new']=fill({t:'vacation',n:'Plan a vacation',path:'not a file, private',place:'Vacation',by:'you',ch:'now',stat:'draft',html:'<p class="text-muted-foreground text-sm">From, to and a note. A request to someone else is a question for M-24.</p>'});
const boardDoc=(n,notes)=>fill({t:'notes',n,w:'full',path:DM.privateNotes,place:'Notes › '+n,by:'you',ch:'today',notes,get stat(){return DM.notes(this.notes.length);},
  get html(){return `<div class="flex flex-col gap-4"><input class="input mx-auto max-w-lg" type="text" data-addnote data-keep="addnote" placeholder="${TX.ed.takeNote}" aria-label="${TX.ed.takeNoteAria}"><div class="grid grid-cols-2 gap-2 md:grid-cols-3" data-notes>${this.notes.map(x=>`<article class="card" data-size="sm"><section>${x.h?`<h4 class="font-semibold">${esc(x.h)}</h4>`:''}<p class="text-sm">${esc(x.b).replace(/\n/g,'<br>')}</p></section></article>`).join('')}</div></div>`;}});
/* i18n:mock */
D['nb:ideas']=boardDoc('Ideas',[{h:'Start page',b:'Show the tower height.'},{h:'',b:'A map of the site.'}]);
Object.assign(TYPE,{ipnet:['net',TX.types.ipnet],devices:['hd',TX.types.devices],cal:['cal',TX.types.cal],time:['clock',TX.types.time],vacation:['sun',TX.types.vacation]});
const netDoc=(n,used,rows,txt)=>fill({t:'ipnet',n,w:'wide',path:DM.inDatabase,by:'A. Keller',ch:'Oct 28',vis:DM.opsInherited,tags:['network'],stat:DM.used(used),html:`<p>${txt} ${DM.netNote[0]} <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="plan">${DM.netNote[1]}</a> ${DM.netNote[2]}</p>`+tableHtml(DM.netCols,rows)});
/* i18n:mock */
D.ip1=netDoc('192.0.2.0/24','4 of 254',[['192.0.2.1','router','Router','Value router.ip'],['192.0.2.2','core-a','Switch',''],['192.0.2.3','core-b','Switch',''],['192.0.2.20','printer office','Printer','']],'Office.');
/* i18n:mock */
D.ip2=netDoc('198.51.100.0/24','2 of 254',[['198.51.100.5','camera gate','Camera',''],['198.51.100.6','sensor tower','Sensor','']],'Devices.');
/* i18n:mock */
D.devs=fill({t:'devices',n:'Network devices',w:'wide',path:'not a file, lives in the database',by:'A. Keller',ch:'Oct 28',vis:'Group ops, inherited',tags:['hardware'],stat:'3 devices',html:tableHtml(['Name','Kind','Room','Ports','Address'],[['router','Router','Server room','8','192.0.2.1'],['core-a','Switch','Server room','48','192.0.2.2'],['core-b','Switch','Workshop','48','192.0.2.3']])});
D.net.kids=[...D.net.kids,'ip1','ip2','devs'];
TYPE.bookmark=['globe',TX.types.bookmark];TYPE.news=['globe',TX.types.news];
BM.forEach(f=>f.items.forEach((b,k)=>{D[`bm:${f.id}/${k}`]=fill({t:'bookmark',n:b.n,path:DM.bookmarkPath,place:'Bookmarks › '+f.n,by:'you',ch:'Oct 20',stat:DM.oneLink,tags:f.id==='work'?['hardware']:[],
  html:`<p><a href="${b.u}" target="_blank" rel="noopener noreferrer">${b.u}</a></p><p>${b.d}</p><div class="alert"><section>${DM.thirdParty}</section></div>`});}));
D['bm:import']=fill({t:'bookmark',n:DM.importBm,w:'wide',path:DM.notAFile,place:'Bookmarks › Import',by:'you',ch:'now',stat:DM.nothing,
  html:`<div class="empty border" data-dropzone><header><figure>${icon('down')}</figure><h2>${DM.dropBm}</h2></header><section><button type="button" class="btn" data-variant="outline" disabled>${DM.chooseFile}</button></section></div><p class="text-muted-foreground text-sm">${DM.bmNote}</p>`});
NEWS.forEach(n=>{D['news:'+n.id]=fill({t:'news',n:n.h,path:DM.newsPath,place:'News › '+FEEDS.find(x=>x.id===n.f).n,by:FEEDS.find(x=>x.id===n.f).n,ch:n.date,stat:DM.oneEntry,html:`<p>${n.b}</p><div class="alert"><section>${DM.newsNote}</section></div>`});});
D['news:sub']=fill({t:'news',n:DM.subscribe,path:DM.notAFile,place:'News › Subscribe',by:'you',ch:'now',stat:DM.later,html:`<p><input class="input" disabled placeholder="${DM.feedHint}" aria-label="${DM.feedAria}"></p><p class="text-muted-foreground text-sm">${DM.feedNote}</p>`});
/* i18n:mock */
D.plan.comments=[{b:'h3',l:'Radio link',who:'J. Roth',when:'Oct 29',t:'Is the radio link backed up by a second path?'},{b:'h3',l:'Radio link',who:'M. Sander',when:'Oct 30',t:'Not yet, it is on the list for spring.'},{b:'t1',l:'Table: Name, Room, Uplink',who:'A. Keller',when:'Nov 02',t:'The uplink of core-b is 1 Gbit for now.'}];
/* Bookmarks are objects: a folder of links in Operations. The import of a browser file comes from New at a collection. */
/* i18n:mock */
D.links=fill({t:'folder',n:'Links',kids:['bk1','bk2','bk3'],path:'not a file, a folder in the workspace',by:'A. Keller',ch:'Oct 20',vis:'Everyone signed in'});
/* i18n:mock */
const LINKS=[['bk1','Ticket system','https://tickets.example.com','Open tickets of the team.'],['bk2','Supplier portal','https://supplier.example.net','Orders and licenses.'],['bk3','Switch manual','https://docs.example.com/switch','Firmware 9, chapter on VLANs.']];
LINKS.forEach(([id,n,u,dsc])=>{D[id]=fill({t:'bookmark',n,path:DM.bookmarkPath,by:'A. Keller',ch:'Oct 20',vis:DM.everyone,desc:dsc,stat:DM.oneLink,
  html:`<p><a href="${u}" target="_blank" rel="noopener noreferrer">${u}</a></p><div class="alert"><section>${DM.thirdParty}</section></div>`});});
D.ops.kids.push('links');D['bm:import'].place=DM.workspace;
/* i18n:mock */
D.rack=fill({t:'page',n:'Rack overview',w:'wide',path:'operations/network/rack.md',by:'A. Keller',ch:'Nov 03',vis:'Everyone signed in',tags:['hardware'],stat:'1 embedded table',desc:'What sits in the rack, with the switch table of the network plan.',
  get html(){const sec=D.plan.doc.secs.find(x=>x[0]==='Core switches'),tb=(sec[1].match(/<div class="table-container">[\s\S]*?<\/table><\/div>/)||[''])[0];
    return `<p>The table below is not a copy. It lives in the network plan and shows here, so a change there shows here too.</p><figure class="editor-embed">${tb}<figcaption>Core switches, from <a href="#" class="font-medium underline underline-offset-4" data-act="open" data-id="plan">Network plan · #t1</a></figcaption></figure><p class="text-muted-foreground text-sm">Paste as a copy instead comes later. A copy gets IDs of its own and no longer follows the source.</p>`;}});
D.net.kids.push('rack');/* i18n:mock */
D.plan.usedIn=[...(D.plan.usedIn||[]),'Rack overview (table #t1)'];
/* ---- UnderDoc: the real data in the workspace of the mockup (sprint 2026-11-08) ----
   Who is signed in, the collections and their trees come from /api/state; a page loads from /api/doc/<id> when it opens.
   What has no backend yet keeps the made-up content of the mockup, marked as a demo. */

/* Strict CSP: markup carries data-style, and this puts it into the CSSOM, which the CSP allows. */
const applyStyles=root=>{if(!root||!root.querySelectorAll)return;if(root.dataset&&root.dataset.style!==undefined)root.style.cssText=root.dataset.style;root.querySelectorAll('[data-style]').forEach(n=>{n.style.cssText=n.dataset.style;});};
new MutationObserver(records=>records.forEach(r=>{r.addedNodes.forEach(applyStyles);if(r.type==='attributes')applyStyles(r.target);})).observe(document.documentElement,{childList:true,subtree:true,attributes:true,attributeFilter:['data-style']});

/* Demo content: the made-up collections stay below the real ones, marked. */
C.forEach(c=>{D[c.id].demo=true;});
S.open={};S.pin={};

async function loadDoc(id){
  const d=D[id];if(!d||d.loading||(d.t!=='page'&&!(d.t==='notes'&&d.real)))return;d.loading=true;d.stale=false;d.html=`<p class="text-muted-foreground text-sm">${TX.ed.loading}</p>`;
  try{
    const r=await fetch('/api/doc/'+pathOf(d.sid||id),{credentials:'same-origin',headers:{Accept:'application/json'}});
    if(!r.ok)throw new Error(String(r.status));
    const a=await r.json();
    delete d.html;
    /* Names and texts from the server are escaped once, here; the rendered HTML of a page comes clean from the server. */
    d.doc={intro:a.intro,secs:a.secs.map(x=>[esc(x[0]),x[1]])};d.desc=esc(a.desc);d.auto=(a.auto||[]).map(s=>({key:esc(s.key),name:esc(s.name),intro:esc(s.intro||''),unnamed:!!s.unnamed,html:s.html||'',items:s.items.map(x=>({n:esc(x.n),url:esc(x.url),note:esc(x.note||'')}))}));d.fields=a.fields||null;d.tags=a.tags.map(esc);d.path=esc(a.path);d.ch=when(a.ch);d.by=d.by||'—';d.vis=a.seenBy?a.seenBy.map(esc).join(', '):DM.everyone;
    d.usedIn=a.usedIn.map(esc);d.uses={ext:(a.ext||[]).map(x=>`<a class="font-medium underline underline-offset-4 break-words" href="${esc(x)}" target="_blank" rel="noopener noreferrer">${esc(x)}</a>`),int:a.links.map(esc),data:[],vals:[],db:[],emb:[]};d.loaded=true;
    /* What a page of the database embeds (M-3): a value by its name, everything else by its kind and where it lives. */
    (a.embeds||[]).forEach(e=>{const at=esc(e.title)+(e.ref.includes('#')?' #'+esc(e.ref.split('#')[1]):'');
      if(e.kind==='value')d.uses.vals.push(`${esc(e.name)} <small>${at}</small>`);else d.uses.emb.push({l:EMBED_KINDS[e.kind]||DM.embedded,x:at});});
    /* The kind of a page and what it breaks (T-20, kinds.js). */
    d.kind=a.kind||'';d.audience=a.audience||'';d.findings=a.findings||[];d.rulesPage=!!a.rulesPage;
    /* Changes by agents nobody checked, the last check, and whether AI maintains the page (ADR-33, kinds.js). */
    d.removed=a.removed||[];d.checked=a.checked||null;d.maintainedByAI=!!a.maintainedByAI;
    if(a.blocks){d.blocks=a.blocks.map(blockOf);d.canEdit=!!a.canEdit;d.by=esc(a.owner||'—');d.created=when(a.created||'',false);d.place=esc(a.place||'');d.canComment=!!a.canComment;d.ncmt=a.comments||0;delete d.cmts;syncBlocks(d);if(S.files)loadAttachments(id);}
  }catch(e){d.html=`<p class="text-muted-foreground text-sm">${TX.ed.loadFailed}</p>`;}
  d.loading=false;render();
}

/* One node of /api/state becomes an object of the mockup's data. */
/* The IDs of the server name files and folders, so they may hold any character. The workspace writes its IDs into its
   markup, so an ID that is not safe there, or that the made-up content uses already, gets a key of its own; SID leads
   from the server's ID to that key. */
const SID={};let keyN=0;
const keyOf=sid=>SID[sid]||(SID[sid]=/[<>"'&`\\]/.test(sid)||sid.length>300||D[sid]?'k'+(++keyN):sid);
const pathOf=sid=>sid.split('/').map(encodeURIComponent).join('/');
function addressOf(key){const sid=D[key].sid||key;if(sid.startsWith('f:'))return '/f/'+pathOf(sid.slice(2));
  /* A key of a module's own (news:<feed>/<entry>) is one segment: an entry ID may hold "//" or "..", which a path would lose. */
  const own=window.UDModules&&UDModules.kind(D[key].t);return '/o/'+(own&&!own.stored?encodeURIComponent(sid):pathOf(sid));}
function addNode(node){
  const id=keyOf(node.id),kids=(node.kids||[]).map(addNode),n=esc(node.n);
  if(node.t==='line'||node.t==='space'){decoDoc(id,node.t);D[id].real=true;D[id].sid=node.id;D[id].db=true;return id;}
  if(node.t==='collection'||node.t==='coll'){collDoc(id,n,kids,node.private?'lock':node.owner?'grid':'folder');D[id].real=true;D[id].owner=esc(node.owner||'—');D[id].private=node.private;}
  else D[id]=fill({t:node.t==='folder'?'folder':node.t==='notes'?'notes':window.UDModules&&UDModules.kind(node.t)?node.t:'page',n,w:node.t==='notes'?'full':'wide',kids,path:esc(node.path||''),by:'—',ch:'',vis:DM.everyone,real:true,why:node.t==='folder'&&!node.owner?DM.folderSource:''});
  D[id].sid=node.id;D[id].kind=node.kind||'';D[id].tags=node.tags?node.tags.map(esc):D[id].tags||[];D[id].db=!!node.owner;D[id].mine=!!node.mine;if(node.role)D[id].role=node.role;
  if(node.owner)D[id].owner=esc(node.owner);if(node.access)D[id].acc=node.access;
  /* Nothing the mockup made up stays on an object of the server (B-53): no date, no person, and who sees one of the
     database only once the server has said it (loadDoc, loadFacts). */
  /* A source is on a disk as the server names it, or no row; the folder source is read by everyone who signs in
     (docs/rights.md), so that stays. */
  const coll=D[id].t==='coll';
  if(coll)Object.assign(D[id],{ch:'',by:'',path:esc(node.path||'')});
  /* What a module shows without keeping it as an object (an entry of one's own feed) has no rights to name (B-54). */
  const kind=window.UDModules&&UDModules.kind(D[id].t),own=!!kind&&!kind.stored;
  /* Only what carries the path of the folder source is known to be read by everyone; a node without owner and path (an
     answer whose tree could not be read) says nothing. */
  D[id].vis=!D[id].db&&!own&&node.path?DM.everyone:'';
  if(node.width)D[id].w=node.width;if(node.contents)D[id].toc=node.contents;D[id].tpl=!!node.template;
  /* The archive (T-34): an archived space is read only; archive tells that the viewer may archive or restore it. */
  D[id].archived=!!node.archived;D[id].archive=!!node.archive;
  return id;
}

/* The layout is part of the address (M-15, T-95): ?w= lists the windows, each as the index of its active tab, a colon and
   its tabs by the IDs of the server, the general tab first and empty when it holds nothing; windows are parted by ";" and
   &f= names the active window. The path stays the document of the active tab. A reload and a sent link open the same
   windows; a tab whose document the reader cannot see is left out. One window with one tab needs no ?w=. Choosing a tab
   or a window puts its document into the path. */
const LAYOUT=/(?:^|&)(?:w|f)=[^&]*/g;
function layoutQuery(){
  const sid=id=>id&&D[id]&&D[id].real?encodeURIComponent(D[id].sid||id):'';
  const rest=location.search.slice(1).replace(LAYOUT,'').split('&').filter(Boolean);
  if(S.wins.length>1||S.wins[0].tabs.length>1)rest.push('w='+S.wins.map(w=>w.a+':'+w.tabs.map(t=>sid(t.d)).join(',')).join(';')+(S.focus?'&f='+S.focus:''));
  return rest.length?'?'+rest.join('&'):'';
}
/* An address of a file (/o/<id>#page=31, #<sheet>!<range>) is not in the window yet when the workspace first draws: the
   address waits until the file is, so neither the path nor the anchor of a hit is lost on the way. */
let fileStarting=false;
/* Tabs shrink to C22's narrowest; when there are more than fit, their row scrolls sideways (B-73). Where it was
   scrolled to is kept through a redraw, and the chosen tab comes into view when it or the room changes. */
const tabsAt=[],tabsSeen=[];
function syncTabs(){
  document.querySelectorAll('.workspace-window > .workspace-tabs > [role=tablist]').forEach(list=>{
    const i=+list.closest('[data-win]').dataset.win,on=list.querySelector('[role=tab][aria-selected=true]'),tab=on&&on.closest('.workspace-tab');
    list.classList.remove('overflow-x-auto','no-scrollbar');
    if(list.scrollWidth<=list.clientWidth+1){tabsAt[i]=0;tabsSeen[i]='';return;}
    list.classList.add('overflow-x-auto','no-scrollbar');list.scrollLeft=tabsAt[i]||0;
    const w=S.wins[i],now=`${w.a}:${w.tabs.length}:${w.tabs[w.a]&&w.tabs[w.a].d}:${list.clientWidth}`;
    if(tab&&tabsSeen[i]!==now){const r=list.getBoundingClientRect(),t=tab.getBoundingClientRect(),z=S.scale/100;
      if(t.left<r.left)list.scrollLeft-=(r.left-t.left)/z;else if(t.right>r.right)list.scrollLeft+=(t.right-r.right)/z;}
    tabsSeen[i]=now;tabsAt[i]=list.scrollLeft;});
}
addEventListener('resize',()=>syncTabs());
document.addEventListener('scroll',e=>{const l=e.target;if(l.matches&&l.matches('.workspace-tabs > [role=tablist]'))tabsAt[+l.closest('[data-win]').dataset.win]=l.scrollLeft;},true);
/* The wheel of a mouse turns the row, which has no scroll bar of its own. */
document.addEventListener('wheel',e=>{const l=e.target.closest&&e.target.closest('.workspace-tabs > [role=tablist].overflow-x-auto');if(l&&Math.abs(e.deltaY)>Math.abs(e.deltaX)){l.scrollLeft+=e.deltaY;e.preventDefault();}},{passive:false});
function syncLayout(){
  if(!S.real||!S.booted||!S.wins.length||fileStarting)return;
  const w=S.wins[S.focus],t=w&&w.tabs[w.a],p=t&&t.d&&addressed(t.d)?addressOf(t.d):location.pathname,q=layoutQuery();
  if(location.pathname!==p||location.search!==q)history.replaceState(history.state,'',p+q+(p===location.pathname?location.hash:''));
}
function layoutFrom(search){
  const m=/[?&]w=([^&]*)/.exec(search);if(!m)return null;
  const f=/[?&]f=([0-3])(?:&|$)/.exec(search);
  const key=x=>{if(!x)return null;try{const k=SID[decodeURIComponent(x)];return k&&D[k]?k:null;}catch(e){return null;}};
  const wins=m[1].split(';').slice(0,4).map(s=>{const c=s.indexOf(':'),ids=s.slice(c+1).split(',').map(key);
    const tabs=[newTab(ids[0],true),...ids.slice(1).filter(Boolean).map(id=>newTab(id))];
    return {tabs,a:Math.max(0,Math.min(parseInt(s.slice(0,c),10)||0,tabs.length-1)),hist:ids[0]?[ids[0]]:[]};}).filter(w=>w.tabs.some(t=>t.d));
  return wins.length?{wins,focus:Math.min(f?+f[1]:0,wins.length-1)}:null;
}
function idFromPath(){
  const dec=p=>p.split('/').map(decodeURIComponent).join('/');
  const m=location.pathname.match(/^\/o\/(.+)$/);if(m)return SID[dec(m[1])];
  const f=location.pathname.match(/^\/f\/(.*)$/);if(f)return SID['f:'+dec(f[1]).replace(/\/$/,'')];
  return null;
}

/* The IDs of the path and of ?w= that only their module knows (an entry of a feed) get their nodes before the windows
   of the address are read (T-146). Returns what the module said of each, by ID. */
async function resolveAddress(){
  const wanted=new Set(),take=f=>{try{const sid=f();if(sid&&!SID[sid])wanted.add(sid);}catch(e){}};
  const p=/^\/o\/(.+)$/.exec(location.pathname);if(p)take(()=>p[1].split('/').map(decodeURIComponent).join('/'));
  const w=/[?&]w=([^&]*)/.exec(location.search);
  if(w)w[1].split(';').forEach(s=>s.slice(s.indexOf(':')+1).split(',').forEach(x=>take(()=>decodeURIComponent(x))));
  const got=new Map();if(!window.UDModules)return got;
  await Promise.all([...wanted].map(async sid=>{const r=await UDModules.resolve(sid);if(r){addNode(r.node);got.set(sid,r);}}));
  return got;
}
/* The anchor of an address, decoded: #<block>, #page=<n> of a PDF, #<sheet>!<range> of a spreadsheet. */
const anchorOf=hash=>{const a=String(hash||'').replace(/^#/,'');try{return decodeURIComponent(a);}catch(e){return a;}};
/* Goes to the place an anchor names in the document the active window shows (T-155), on load, by a link and by a change
   of the address. A page not loaded yet goes there once it is drawn (search.js). */
function goAnchor(id,anchor){
  const d=D[id];if(!d||!anchor)return;
  if(d.t==='file'){const page=/^page=([1-9][0-9]{0,4})$/.exec(anchor);
    if(page)pdfGoto(d.sid,+page[1]);else if(window.UDSheets)UDSheets.goto(d.sid,anchor);}
  else{const w=S.wins[S.focus]||S.wins[0],t=w.tabs[w.a];if(t&&t.d===id)t.hl={d:id,anchor,heading:'',terms:[],scroll:true};}
  render();
}

/* Collections of the database: made and renamed through the API (ADR-19). */
const same={credentials:'same-origin',headers:{'Content-Type':'application/json',Accept:'application/json'}};
/* A folder of the database: made in a collection or folder, named in place. */
async function createFolder(parent,title){
  try{const r=await fetch('/api/folders',{...same,method:'POST',body:JSON.stringify({title,parent:D[parent].sid})});if(!r.ok)throw new Error(String(r.status));
    const node=await r.json();node.owner=S.user.name;node.mine=true;const id=addNode(node);D[parent].kids.push(id);S.tog[parent]=true;rebuildPlaces();S.just=id;renameHere(id);}
  catch(e){toast(e.message==='403'?TX.msg.mayNotAdd:TX.msg.folderFailed);}
}
/* A collection turns into a folder and back: the same object, shown in nav2 or only in nav3 (ADR-16). */
/* What others may do (ADR-20): only the owner sets it, and the database keeps it; made-up content keeps it here. If the
   server refuses, the level goes back. */
const isOwner=id=>!D[id].db||!!D[id].mine||RANK[D[id].role]>=4;
async function setAccess(id,level){
  const before=D[id].acc;if(level)D[id].acc=level;else delete D[id].acc;render();
  if(!D[id].db)return;
  try{const r=await inTurn('acc:'+id,'/api/objects/'+encodeURIComponent(D[id].sid)+'/access',{method:'POST',body:JSON.stringify({access:level})});if(!r.ok)throw new Error(String(r.status));
    window.UDFactsChanged();}
  catch(e){if((D[id].acc||'')===(level||'')){if(before)D[id].acc=before;else delete D[id].acc;render();}toast(e.message==='403'?TX.msg.ownerSets:TX.msg.accessFailed);}
}
/* The archive of spaces (T-34, docs/rights.md#archived-spaces). Every word stands in TA, so the translation (T-32) finds
   them in one place. ARCH holds the archived spaces the viewer may read, loaded when the archive is shown; they sit in C
   marked arch, so they open like any collection, but nav2 lists them apart and the settings never keep them. */
const TA=TX.arch;
let ARCH=[];
async function loadArchive(quiet){
  let st;try{const r=await fetch('/api/state?archive=1',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)return;st=await r.json();}catch(e){return;}
  C.splice(0,C.length,...C.filter(c=>!c.arch));
  ARCH=st.collections.filter(n=>n.archived).map(addNode);
  ARCH.forEach(id=>C.push(asTop({id,i:'box',arch:true})));
  if(quiet)return;
  rebuildPlaces();render();
}
function hideArchive(){ARCH.forEach(id=>{delete S.open[id];});C.splice(0,C.length,...C.filter(c=>!c.arch));ARCH=[];rebuildPlaces();render();}
async function setArchived(id,on){
  if(on&&!window.confirm(TA.ask(D[id].n)))return;
  try{const r=await fetch('/api/objects/'+encodeURIComponent(D[id].sid)+'/archive',{...same,method:'PUT',body:JSON.stringify({archived:on})});if(!r.ok)throw new Error(String(r.status));}
  catch(e){toast(e.message==='403'?TA.refused:TA.failed);return;}
  /* Restored, the roles inside come back as they were: the workspace loads again to show them. */
  if(!on){location.reload();return;}
  D[id].archived=true;const ro=x=>{if(D[x]&&D[x].db){D[x].role='read';(D[x].kids||[]).forEach(ro);}};ro(id);
  const i=C.findIndex(c=>c.id===id&&!c.arch);if(i>=0)C.splice(i,1);delete S.open[id];
  if(S.showArch)await loadArchive();toast(TA.done);rebuildPlaces();render();
}
async function convertKind(id,kind){
  if(D[id].db){try{const r=await fetch('/api/objects/'+encodeURIComponent(D[id].sid)+'/kind',{...same,method:'POST',body:JSON.stringify({kind})});if(!r.ok)throw new Error(String(r.status));}
    catch(e){toast(e.message==='403'?TX.msg.mayNotChange:TX.msg.turnedFailed(TYPE[kind][1]));return;}}
  D[id].t=kind==='folder'?'folder':'coll';D[id].i=kind==='folder'?'folder':'grid';rebuildPlaces();render();
}
async function createCollection(parent,title){
  try{const r=await fetch('/api/collections',{...same,method:'POST',body:JSON.stringify({title,parent})});if(!r.ok)throw new Error(String(r.status));
    placeCollection(await r.json(),parent,true);
  }catch(e){S.toast=TA.notCollection;render();setTimeout(()=>{S.toast='';render();},2400);}
}
/* placeCollection puts a collection the server made where it belongs; rename writes its name in place, which the dialog
   of a new collection at the top has asked already. */
function placeCollection(node,parent,rename){
  node.t='collection';node.owner=S.user.name;node.mine=true;node.role='owner';const id=addNode(node);
  if(parent){D[parent].kids.push(id);S.tog[parent]=true;rebuildPlaces();onlyThis(COLL[id]?COLL[id].id:parent);}
  else{C.splice(C.filter(c=>D[c.id]&&D[c.id].real).length,0,asTop({id,i:'grid'}));rebuildPlaces();onlyThis(id);}
  S.view='workspace';S.rail=true;S.just=id;if(rename)renameHere(id);else render();
}
/* The name of something new is written where it appears, in nav2 or in nav3: Enter or leaving the field keeps it,
   Escape keeps the name it got. */
function renameHere(id){S.ren=id;render();const f=document.querySelector('[data-ren]');if(f){f.focus();f.select();}}
/* The name in the settings of a collection. Enter and leaving the field take it too: a redraw while it is typed puts the
   text back (data-keep), and the browser then tells no change of what a script put there. */
function nameDone(x){const v=x.value.trim(),cid=x.dataset.cname;if(!v||!D[cid]||esc(v)===D[cid].n)return false;D[cid].n=esc(v);if(D[cid].real)renameObject(cid,v);return true;}
document.addEventListener('focusout',e=>{const x=e.target;if(!rendering&&x.dataset&&x.dataset.cname!==undefined&&nameDone(x))setTimeout(render);});
function renameDone(x){const id=x.dataset.ren,v=x.value.trim();if(S.ren!==id)return;S.ren=null;
  if(v&&v!==plain(D[id].n)){D[id].n=esc(v);if(D[id].real)renameObject(id,v);}render();}
async function renameObject(id,title){
  try{const r=await inTurn('title:'+id,'/api/objects/'+encodeURIComponent(id),{method:'PATCH',body:JSON.stringify({title})});if(!r.ok)throw new Error(String(r.status));}
  catch(e){S.toast=TA.notRenamed;render();setTimeout(()=>{S.toast='';render();},2400);}
}

/* Pages of the database are blocks of Markdown (ADR-19). The view shows each block rendered by the server. Editing writes
   the whole page in one editor (ADR-21, web/editor, editor.js): CodeMirror 6 with a live preview, the blocks joined with
   a hidden marker line before each, where the handle of the block shows. The editor saves about a second after typing
   stops and when it is left, block by block through the same API. */
const ALIGNS=['center','right'];
const blockOf=b=>({id:esc(b.id),html:b.html,md:esc(b.md),raw:b.md,usedIn:(b.usedIn||[]).map(esc),cmts:b.comments||0,align:ALIGNS.includes(b.align)?b.align:'',
  parts:(b.parts||[]).map(p=>({id:p.id,name:p.name||'',usedIn:p.usedIn||[]})),ai:b.ai||null});
function syncBlocks(d){d.doc={intro:d.blocks.map(b=>b.html).join(''),secs:[]};d.ch=d.ch||'';}
/* The bar sits once above the page (2026-11-09, ADR-21): a bar that follows the cursor jumps with every line and covers
   the text above it, and M-8 asks for a bar above the page. It acts on the selection of the editor; "/" at the start of an
   empty line opens the same kinds as a menu. */
const E_=TX.ed,KINDS=[['p','text'],['h1','heading'],['h2','heading'],['h3','heading'],['ul','list'],
  ['ol','olist'],['todo','check'],['quote','quote'],['code','code']].map(([k,i])=>[k,E_.kinds[k],i]);
const SLASH=[...KINDS.map(k=>({k:k[0],n:k[1],i:k[2]})),{k:'hr',n:E_.divider,i:'hr'},{k:'table',n:E_.table,i:'table'},
  {k:'embed',n:E_.embed,i:'link',hint:E_.embedHint},{k:'secret',n:E_.password,i:'lock',hint:E_.passwordHint},{k:'image',n:E_.image,i:'images',later:E_.filesLater},{k:'file',n:E_.file,i:'page',later:E_.filesLater}];
/* The table tools of the bar (M-8): shown while the cursor stands in a table; each writes the table again as Markdown. */
Object.assign(I,{rowup:'<rect x="3" y="11" width="18" height="9" rx="1"/><path d="M12 3v6M9 6h6"/>',rowdown:'<rect x="3" y="4" width="18" height="9" rx="1"/><path d="M12 15v6M9 18h6"/>',
  colleft:'<rect x="11" y="3" width="9" height="18" rx="1"/><path d="M3 12h6M6 9v6"/>',colright:'<rect x="4" y="3" width="9" height="18" rx="1"/><path d="M15 12h6M18 9v6"/>',
  rowdel:'<rect x="3" y="7" width="18" height="10" rx="1"/><path d="m9 10 6 4M15 10l-6 4"/>',coldel:'<rect x="7" y="3" width="10" height="18" rx="1"/><path d="m10 9 4 6M14 9l-4 6"/>',
  alleft:'<path d="M4 6h16M4 10h10M4 14h16M4 18h10"/>',alcenter:'<path d="M4 6h16M7 10h10M4 14h16M7 18h10"/>',alright:'<path d="M4 6h16M10 10h10M4 14h16M10 18h10"/>'});
const TABLE=[['rowAbove','rowup'],['rowBelow','rowdown'],['colLeft','colleft'],['colRight','colright'],
  ['rowDelete','rowdel'],['colDelete','coldel'],['alignLeft','alleft'],['alignCenter','alcenter'],['alignRight','alright']].map(([k,i])=>[k,E_.tables[k],i]);
const FMT=['bold','italic','strike','code','link'].map(k=>[k,E_.formats[k],k]);
/* Every block has a handle at its left, shown on hover, as Docmost has one (the idea only): its menu copies the address
   to embed the block, comments on it and says where it is used. In reading it opens the block for editing; in the editor
   it moves the block and deletes it (2026-11-09). */
function handleHtml(d,w,i,b,inEditor,end){
  const open=S.bmenu&&S.bmenu.w===i&&S.bmenu.id===b.id,may=d.canEdit,cmt=!!d.canComment,used=b.usedIn||[],k=d.blocks.findIndex(x=>x.id===b.id);
  const item=(attrs,ico,label,more='')=>`<button type="button" role="menuitem" ${attrs}>${icon(ico)}<span>${label}</span>${more}</button>`;
  const E=TX.ed,edit=inEditor?item(`data-act="edmove" data-w="${i}" data-id="${b.id}" data-k="up"${k>0?'':' disabled'}`,'up',E.moveUp)
    +item(`data-act="edmove" data-w="${i}" data-id="${b.id}" data-k="down"${k>=0&&k<d.blocks.length-1?'':' disabled'}`,'down',E.moveDown)
    +item(`data-act="eddel" data-w="${i}" data-id="${b.id}"`,'trash',E.remove)
    :item(`data-act="blkedit" data-w="${i}" data-id="${b.id}"${may?'':` disabled title="${noEdit(w.d)}"`}`,'pencil',E.editBlock);
  /* The menu is drawn open by this script (c22.js is not loaded): the popover of C22's .dropdown-menu, aria-hidden false. */
  const moving=open&&may&&S.bmove&&S.bmove.w===i&&S.bmove.id===b.id;
  const menu=moving?`<div data-popover aria-hidden="false"${end?' data-align="end"':''} class="w-72 max-w-[92vw] p-0">${moveMenuHtml(d,i,b)}</div>`:open?`<div data-popover aria-hidden="false"${end?' data-align="end"':''}><div role="menu" aria-label="${E.block(b.id)}">
    ${item(`data-act="blkaddr" data-w="${i}" data-id="${b.id}"`,'link',E.copyAddress,`<span class="ms-auto font-mono text-xs text-muted-foreground">#${b.id}</span>`)}
    ${edit}
    ${may?moveToHtml(i,b):''}
    ${item(`data-act="bcmt" data-w="${i}" data-id="${b.id}"${cmt?'':` disabled title="${E.onlyRead}"`}`,'chat',E.comment,b.cmts?`<span class="ms-auto text-xs text-muted-foreground">${b.cmts}</span>`:'')}
    ${may?`<div class="button-group w-full" role="group" aria-label="${E.alignBlock}">${[['left','alleft',E.alignLeft],['center','alcenter',E.center],['right','alright',E.alignRight]].map(x=>`<button type="button" class="btn flex-1" data-variant="outline" data-size="sm" data-act="balign" data-w="${i}" data-id="${b.id}" data-k="${x[0]}" aria-pressed="${(b.align||'left')===x[0]}" aria-label="${x[2]}" title="${x[2]}">${icon(x[1])}</button>`).join('')}</div>`:''}
    <hr role="separator"><div role="heading">${used.length?E.usedIn(used.join(', ')):E.unused}</div></div></div>`:'';
  /* C22's handle: a .dropdown-menu at the start of the block (in a card at its end), its trigger the grip. */
  /* No white space between its tags: in the editor it stands inside CodeMirror's text, which keeps white space. */
  return `<div class="dropdown-menu editor-handle"${end?' data-align="end"':''}><button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-act="bmenu" data-w="${i}" data-id="${b.id}"${may?' data-drag':''} aria-haspopup="menu" aria-expanded="${open}" aria-label="${E.block(b.id)}" title="${E.handle(b.id,inEditor)}">${icon('grip')}</button>${menu}</div>`.replace(/>\s+</g,'><');
}
/* Moving a block into another page of the database (M-3, ADR-22): its parts and section go along, every reference
   follows and the old address redirects. The pages offered are those of the database the workspace knows; the server
   refuses one the viewer may not change. It goes to the end of the other page. */
function moveToHtml(i,b){return `<button type="button" role="menuitem" data-act="bmoveto" data-w="${i}" data-id="${b.id}">${icon('send')}<span>${TX.ed.moveToPage}</span></button>`;}
/* The page choice takes the place of the menu: C22's .command, a search field over the pages, each with its place as the
   second line. Names and places are escaped already. */
function moveMenuHtml(d,i,b){
  const here=Object.keys(D).find(k=>D[k]===d),pages=Object.keys(D).filter(k=>k!==here&&D[k].t==='page'&&D[k].db&&D[k].real&&D[k].sid)
    .sort((x,y)=>String(D[x].n).localeCompare(String(D[y].n)));
  const E=TX.ed,head=`bmh-${i}-${b.id}`,items=pages.map(k=>{const place=placeOf(k);
    return `<button type="button" role="menuitem" class="text-start" data-act="bmovego" data-w="${i}" data-id="${b.id}" data-to="${k}" data-filter="${D[k].n}" data-keywords="${place}">${icon('page')}<div><span>${D[k].n}</span><small>${place}</small></div></button>`;}).join('');
  return `<div class="command" data-menu="move" aria-label="${E.pageToMove}"><header><button type="button" class="btn" data-variant="ghost" data-size="icon-xs" data-act="bmoveback" data-w="${i}" data-id="${b.id}" aria-label="${E.backToMenu}" title="${E.backToMenu}">${icon('back')}</button><input data-mfilter value="${esc(S.bmove.q)}" placeholder="${E.searchPage}" aria-label="${E.searchPage}" autocomplete="off" spellcheck="false" role="combobox" aria-expanded="true"></header><div role="menu" class="scrollbar-sm" data-empty="${E.noPage}"><div role="group" aria-labelledby="${head}"><span role="heading" id="${head}">${E.moveBlockTo(b.id)}</span>${items}</div></div></div>`;
}
async function moveToPage(i,key,block,target){
  const d=D[key],to=D[target];if(!d||!to||!d.sid||!to.sid)return;
  const e=EDS[key];
  if(e){await e.ed.flush();if(e.ed.dirty){toast(TX.msg.notSavedYet);return;}}
  const r=await fetch('/api/pages/'+pathOf(d.sid)+'/blocks/'+encodeURIComponent(block)+'/move',{method:'POST',credentials:'same-origin',
    headers:{'Content-Type':'application/json',Accept:'application/json'},body:JSON.stringify({page:to.sid,end:true})}).catch(()=>null);
  if(!r||!r.ok){toast(r&&r.status===403?TX.msg.mayNotChangeName(to.n):TX.msg.blockNotMoved);return;}
  S.bmove=null;S.bmenu=null;
  /* The block leaves the page here too, at once: an editor made again before the page is loaded starts from d.blocks. */
  if(d.blocks)d.blocks=d.blocks.filter(x=>x.id!==block);
  if(EDS[key]===e&&e){delete EDS[key];e.ed.discard();}
  reloadDoc(key,target);
  toast(TX.msg.movedTo(to.n));
}
function blocksHtml(d,w,i){
  const key=Object.keys(D).find(k=>D[k]===d);
  if(d.t==='notes'&&!(editing(w)&&d.canEdit))return notesHtml(d,w,i);
  /* Each block is C22's wrapper in the typeset flow: div[data-block] with its handle, then what the block renders. */
  if(!(editing(w)&&d.canEdit))return d.blocks.length?d.blocks.map(b=>`<div id="w${i}${b.id}" data-block="${b.id}"${d.db&&d.sid?` data-page="${esc(d.sid)}"`:''}${b.align?` class="text-${b.align}"`:''}${b.parts&&b.parts.length?` data-parts="${esc(JSON.stringify(b.parts))}"`:''}>${handleHtml(d,w,i,b)}${d.db&&d.sid&&window.UDExchange?UDExchange.blockHtml(d.sid,b):b.html}${window.UDKinds?UDKinds.blockHint(d,b,key):''}</div>`).join('')+(window.UDKinds?UDKinds.removedHtml(d,key):''):`<p class="text-muted-foreground">${TX.ed.empty}${d.canEdit?' '+TX.ed.clickToWrite:''}</p>${window.UDKinds?UDKinds.removedHtml(d,key):''}`;
  /* A new editor starts from the blocks: not while they are stale or on their way (B-57). One that runs is not touched. */
  if(!EDS[key]&&(d.stale||d.loading))return `<p class="text-muted-foreground text-sm">${TX.ed.loading}</p>`;
  return edHtml(d,i,key);
}

/* Quick notes of the database (M-8): a board of small cards, newest first, with a field on top to add one. Each card is a
   block of the board, so it has its handle, comments and versions; editing the board writes its cards as a page. */
function notesHtml(d,w,i){
  /* C22's quick notes: a field to add, a grid of small cards, each a block with its handle in its top corner. */
  const add=d.canEdit?`<input class="input mx-auto max-w-lg" type="text" data-addnote data-keep="addnote:${d.sid||d.n}" placeholder="${TX.ed.takeNote}" aria-label="${TX.ed.takeNoteAria}">`:'';
  const cards=d.blocks.map(b=>`<article class="card${b.align?' text-'+b.align:''}" data-size="sm" id="w${i}${b.id}" data-block="${b.id}">${handleHtml(d,w,i,b,false,true)}<section>${b.html}</section></article>`).join('');
  return `<div class="flex flex-col gap-4">${add}${cards?`<div class="grid grid-cols-2 gap-2 md:grid-cols-3" data-notes>${cards}</div>`:`<p class="text-muted-foreground">${TX.ed.noNotes}</p>`}</div>`;
}
async function addCard(key,md){
  const d=D[key];
  try{const r=await fetch(pageURL(key)+'/blocks',{...same,method:'POST',body:JSON.stringify({after:'',md})});if(!r.ok)throw new Error(String(r.status));
    d.blocks.unshift(blockOf(await r.json()));syncBlocks(d);d.ch='now';render();const n=document.querySelector('[data-addnote]');if(n)n.focus();}
  catch(e){toast(e.message==='403'?TX.msg.mayNotChange:TX.msg.noteNotKept);}
}
/* New with Quick notes chosen: the card goes on top of the account's board, made in the private notes the first time. */
async function quickNote(md){
  try{const r=await fetch('/api/notes',{...same,method:'POST',body:JSON.stringify({md})});if(!r.ok)throw new Error(String(r.status));
    const a=await r.json();let key=SID[a.board.id];
    if(!key||!D[key]){a.board.t='notes';key=addNode(a.board);const parent=SID[a.in];if(parent&&D[parent]&&!D[parent].kids.includes(key))D[parent].kids.unshift(key);rebuildPlaces();}
    D[key].loaded=false;delete D[key].blocks;await loadDoc(key);openDoc(key);render();}
  catch(e){toast(TX.msg.noteNotKept);}
}
/* The editor of a page lives on through every render: render() draws an empty place for it, and mountEditors() puts the
   same editor back there, with its text, selection and undo. An editor whose place is gone is saved and closed. */
const EDS={};
function edHtml(d,i,key){
  const note=S.edNote&&S.edNote[key];
  /* The editor of C22 (.editor) is CodeMirror's root inside the place; a note above it is a question in place (.item). */
  return `<div class="flex flex-col gap-2" data-edpage="${key}">${note?`<article class="item" data-variant="muted" data-size="sm" role="status" data-ednote="${key}"><section><p class="text-sm">${TX.ed.changedElsewhere}</p></section><aside><button type="button" class="btn" data-variant="outline" data-size="xs" data-act="edcopy" data-w="${i}">${TX.ed.copyMine}</button><button type="button" class="btn" data-variant="outline" data-size="xs" data-act="ednote" data-w="${i}">${TX.ed.close}</button></aside></article>`:''}
    <div data-cmhost="${key}" data-w="${i}"></div></div>`;
}
/* The bar is a row of the window while its page is written, between the head and the content, outside what scrolls, so
   it stays in place (2026-11-10). It drives the editor of the page; its buttons keep the selection in the editor. It is
   C22's .editor-bar as a row of .workspace-main: the kind first, then its groups (T-12). */
function edBarHtml(key,i){
  const E=TX.ed,e=EDS[key],b=(act,k,title,ico,aria=title)=>`<button type="button" class="btn" data-variant="ghost" data-size="icon-sm" data-act="${act}" data-w="${i}"${k?` data-k="${k}"`:''} title="${title}" aria-label="${aria}">${icon(ico)}</button>`;
  return `<div class="editor-bar" role="toolbar" aria-label="${E.write}" data-edbar="${key}">
      <select class="select" data-size="sm" data-edtype="${key}" aria-label="${E.turnInto}" title="${E.turnInto}">${KINDS.map(k=>`<option value="${k[0]}"${k[0]===((e&&e.kind)||'p')?' selected':''}>${k[1]}</option>`).join('')}</select>
      <div role="group" aria-label="${E.format}">${FMT.map(f=>b('edfmt',f[0],f[1],f[2])).join('')}${b('edsecret','',E.secretTitle,'lock',E.password)}</div>
      <div role="group" aria-label="${E.table}" data-edtable="${key}"${e&&e.table?'':' hidden'}>${TABLE.map(f=>b('edtable',f[0],f[1],f[2])).join('')}</div>
      <div role="group" aria-label="${E.markedText}" data-edsel="${key}"${e&&e.marked?'':' hidden'}>${b('edselcopy','',E.copyTitle,'copy',E.copyAria)}${b('edselembed','',E.embedTitle,'link',E.embedAria)}<input class="input" data-size="sm" data-edvalname="${key}" data-keep="edval:${key}" placeholder="${E.valuePlaceholder}" aria-label="${E.valueName}" maxlength="80">${b('edselvalue','',E.valueTitle,'list',E.valueAria)}</div>
      <small data-edstatus="${key}">${esc((e&&e.status)||'')}</small></div>`;
}
const edAPI=key=>{
  const call=async(url,init)=>{const r=await fetch(pageURL(key)+url,{...same,...init});
    if(r.status===409){const e=new Error('409');try{e.inUse=(await r.json()).inUse;}catch(x){}throw e;}
    if(!r.ok){const e=new Error(String(r.status));try{e.detail=(await r.json()).error;}catch(x){}throw e;}return r.status===204?null:r.json();};
  return {
    load:async()=>{const r=await fetch('/api/doc/'+pathOf(D[key].sid),{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));return ((await r.json()).blocks||[]).map(b=>({id:b.id,md:b.md,usedIn:b.usedIn}));},
    edit:(id,md,ways,copied)=>call('/blocks/'+encodeURIComponent(id),{method:'PUT',body:JSON.stringify({md,...(ways?{ways}:{}),...(copied?{copied}:{})})}),
    remove:(id,ways)=>call('/blocks/'+encodeURIComponent(id),{method:'DELETE',...(ways?{body:JSON.stringify({ways})}:{})}),
    mark:(id,start,end,name)=>call('/blocks/'+encodeURIComponent(id)+'/parts',{method:'POST',body:JSON.stringify({start,end,name})}),
    excerpt:async(id,start,end)=>(await call('/blocks/'+encodeURIComponent(id)+'/excerpt',{method:'POST',body:JSON.stringify({start,end})})).md,
    lost:async(id,md)=>(await call('/blocks/'+encodeURIComponent(id)+'/lost',{method:'POST',body:JSON.stringify(md===null?{delete:true}:{md})})).inUse,
    move:(id,after)=>call('/blocks/'+encodeURIComponent(id)+'/move',{method:'POST',body:JSON.stringify({after})}),
    add:(after,md,copied)=>call('/blocks',{method:'POST',body:JSON.stringify({after,md,...(copied?{copied}:{})})}),
  };
};
/* What the editor saved, the page keeps for reading, as the server answered it. */
function edSaved(key){
  const d=D[key],done=()=>{syncBlocks(d);d.ch='now';if(gearOpen(key))loadVersions(key);};
  return {
    /* The answer of a write names what the page breaks now (T-20). */
    edited:b=>{const x=d.blocks.find(y=>y.id===b.id),n=blockOf(b);if(x){x.html=n.html;x.md=n.md;x.raw=n.raw;x.usedIn=n.usedIn;x.ai=n.ai;}d.findings=b.findings||[];done();},
    added:(b,after)=>{const k=after?d.blocks.findIndex(x=>x.id===after)+1:0;d.blocks.splice(k,0,blockOf(b));d.findings=b.findings||[];done();},
    removed:id=>{d.blocks=d.blocks.filter(x=>x.id!==id);done();},
    moved:(id,after)=>{const k=d.blocks.findIndex(x=>x.id===id);if(k<0)return;const [b]=d.blocks.splice(k,1);d.blocks.splice(after?d.blocks.findIndex(x=>x.id===after)+1:0,0,b);done();},
  };
}
/* The status line counts along while one writes (B-71), at most every 300 ms, and only its own line is drawn again. */
const counting={};
function countSoon(key){
  if(counting[key])return;
  counting[key]=setTimeout(()=>{delete counting[key];if(!D[key])return;S.wins.forEach((w,i)=>{if(w.tabs[w.a]&&w.tabs[w.a].d===key){const f=document.querySelector(`[data-win="${i}"] .workspace-main > footer`);if(f)f.outerHTML=statusHtml(D[key]);}});},300);
}
function makeEditor(key){
  const d=D[key],e={key,w:S.focus,kind:'p',status:''};
  const show=(sel,v,attr)=>{const n=document.querySelector(`[${sel}="${key}"]`);if(n)n[attr]=v;};
  e.ed=window.UnderDocEditor.create({
    blocks:d.blocks.map(b=>({id:b.id,md:b.raw,usedIn:(b.usedIn||[]).map(plain),align:b.align,parts:b.parts||[]})),
    label:TX.ed.markdown(plain(d.n)),
    /* Where a copy from this page comes from (T-41). */
    page:d.sid,
    api:edAPI(key),
    handle:id=>{const b=d.blocks.find(x=>x.id===id)||{id,usedIn:[]};return handleHtml(d,at(e.w),e.w,b,true);},
    slash:SLASH.map(x=>({...x,icon:icon(x.i)})),
    embed:ref=>{const [sid,blk]=ref.split('#'),k=Object.keys(D).find(x=>D[x].sid===sid);return {label:(k?plain(D[k].n):TX.ed.page(sid))+(blk?' · #'+blk:''),href:'/o/'+sid+(blk?'#'+blk:'')};},
    /* Passwords in the text (ADR-7): the masks of the editor reveal, copy and change through secrets.js. */
    secret:window.UDSecrets?UDSecrets.forEditor():null,
    on:{
      kind:k=>{e.kind=k;show('data-edtype',k,'value');},
      table:on=>{e.table=on;show('data-edtable',!on,'hidden');},
      selection:on=>{e.marked=on;show('data-edsel',!on,'hidden');},
      status:s=>{e.status=s;show('data-edstatus',s,'textContent');countSoon(key);},
      hint:t=>toast(t),
      secret:()=>window.UDSecrets?UDSecrets.make(d.sid):Promise.resolve(null),
      /* A value typed as text that looks like a password becomes one, when the writer says so (ADR-7). */
      secretFrom:v=>window.UDSecrets?UDSecrets.makeFrom(d.sid,v):Promise.resolve(null),
      /* A pasted or dropped image becomes an attachment of the page (ADR-28). */
      upload:f=>uploadAttachment(key,f),
      /* A text that breaks a blocking writing rule (T-20) says which and how to fix it. */
      error:err=>toast(err&&err.message==='403'?TX.msg.mayNotChangePage:err&&err.message==='400'&&err.detail?TX.msg.stays(UDI18n.said(err.detail)):TX.msg.saveFailed),
      conflict:text=>{S.edNote=S.edNote||{};S.edNote[key]=text;if(EDS[key]===e){delete EDS[key];e.ed.discard();}reloadDoc(key);},
      saved:edSaved(key),
      inUse:q=>askWays(q.inUse).then(m=>m&&Object.fromEntries(Object.entries(m).map(([ref,w])=>[ref.split('#')[1],w]))),
    },
  });
  return e;
}
/* The editor is loaded when it is first needed, not with every page: on the way into editing, when the pointer comes to
   the reading or editing button, or in an idle moment when editing is likely (pages open for editing, or an editable page
   is open). Its URL carries the version of the assets, so the browser keeps it until the next release (2026-11-09). */
let editorLoad=null;
function needEditor(){
  if(window.UnderDocEditor)return Promise.resolve();
  if(editorLoad)return editorLoad;
  if(editorLoad===false)return Promise.reject(new Error('editor'));
  const v=(document.querySelector('script[src*="/assets/app/demo.js"]')?.src.split('?v=')[1])||'';
  editorLoad=new Promise((ok,fail)=>{const s=document.createElement('script');s.src='/assets/app/editor/editor.js?v='+v;s.dataset.editor='';s.onload=ok;s.onerror=()=>{editorLoad=null;fail(new Error('editor'));};document.head.append(s);});
  return editorLoad;
}
function editorLikely(){
  if(window.UnderDocEditor||editorLoad)return;
  const t=at(S.focus),d=t&&D[t.d];
  if(S.openEdit||d&&d.blocks&&d.canEdit)(window.requestIdleCallback||(f=>setTimeout(f,1500)))(()=>{needEditor().catch(()=>{});});
}
document.addEventListener('pointerover',e=>{if(e.target.closest&&e.target.closest('[data-mode]'))needEditor().catch(()=>{});});
let edPending=null;
function mountEditors(focusKey,want){
  const seen=new Set();
  editorLikely();
  /* Where the cursor was to go while the editor was still loading, it goes once it is there. */
  if(edPending&&window.UnderDocEditor){focusKey=focusKey||edPending.f;want=want||edPending.w;edPending=null;}
  document.querySelectorAll('[data-cmhost]').forEach(h=>{const key=h.dataset.cmhost;
    if(!window.UnderDocEditor){h.innerHTML=`<p class="text-muted-foreground text-sm">${editorLoad===false?TX.ed.editorFailed:TX.ed.editorLoading}</p>`;
      if(focusKey||want)edPending={f:focusKey,w:want};
      if(editorLoad!==false)needEditor().then(()=>render(),()=>{editorLoad=false;render();});return;}
    if(seen.has(key)){h.innerHTML=`<p class="text-muted-foreground text-sm">${TX.ed.otherWindow}</p>`;return;}
    seen.add(key);const e=EDS[key]||(EDS[key]=makeEditor(key));e.w=+h.dataset.w;h.append(e.ed.dom);e.ed.refresh();
    const sel=document.querySelector(`[data-edtype="${key}"]`);if(sel)sel.value=e.kind;});
  /* An editor whose page is no longer written is saved and closed; reading shows what it saved. */
  Object.keys(EDS).filter(k=>!seen.has(k)).forEach(k=>{const e=EDS[k];delete EDS[k];Promise.resolve(e.ed.destroy()).finally(()=>render());});
  if(want&&EDS[want.d]){if(want.id)EDS[want.d].ed.focusBlock(want.id);else EDS[want.d].ed.focus();}
  else if(focusKey&&EDS[focusKey])EDS[focusKey].ed.focus();
}
/* A block is dragged by its handle (blockdrag.js), by who may change the page (only their handles carry data-drag). In reading the block itself is hidden and
   a gap with a copy of it (C22's .dropgap) moves between the blocks; a drop moves it through the API, and the view shows
   the new order at once and goes back if the server refuses. In the editor the editor hides it and draws the gap, and a
   drop moves its text with its marker, which saving then moves on the server (2026-11-10). */
const BDRAG={
  pick(h){const i=+h.dataset.w,t=at(i),d=t&&D[t.d];if(!d||!d.blocks)return null;
    if(h.closest('[data-cmhost]')){const e=EDS[t.d];return e?{id:h.dataset.id,key:t.d,ed:e.ed}:null;}
    const el=h.closest('[data-block]');return el?{id:h.dataset.id,key:t.d,el}:null;},
  rows(c){if(c.ed)return c.ed.blockRects();
    return [...c.el.parentElement.querySelectorAll(':scope>[data-block]')].map(n=>{const r=n.getBoundingClientRect();return {id:n.dataset.block,top:r.top,bot:r.bottom};});},
  scroller:c=>(c.ed?c.ed.dom:c.el).closest('[data-sc]'),
  show(c,k){
    if(c.ed){c.ed.dragShow(c.id,k);return;}
    if(!c.el.isConnected)return;
    /* C22 shows only the first lines of the held block in the gap (.dropgap.held in .typeset). */
    if(!c.gap){c.gap=document.createElement('div');c.gap.className='dropgap held';const copy=c.el.cloneNode(true);
      ['id','data-block'].forEach(a=>copy.removeAttribute(a));copy.querySelectorAll('.editor-handle,[data-comment]').forEach(x=>x.remove());copy.querySelectorAll('[data-act]').forEach(x=>x.removeAttribute('data-act'));
      c.gap.append(copy);c.el.style.display='none';}
    const others=[...c.el.parentElement.querySelectorAll(':scope>[data-block]')].filter(n=>n!==c.el);
    if(k<others.length)others[k].before(c.gap);else others[others.length-1].after(c.gap);},
  end(c,after){
    if(c.ed){c.ed.dragEnd(after);return;}
    if(c.gap)c.gap.remove();c.el.style.display='';
    if(after!==null)moveBlockTo(c.key,c.id,after);}
};
/* A block is aligned left, center or right from the menu of its handle (ADR-16, M-8): the alignment belongs to the block,
   not to its Markdown, so the text stays as written. The view changes at once and goes back if the server refuses. */
async function alignBlock(key,id,align){
  const d=D[key],b=d.blocks.find(x=>x.id===id);if(!b)return;const before=b.align,to=align==='left'?'':align;
  const show=a=>{b.align=a;if(EDS[key])EDS[key].ed.setAlign(id,a);render();};
  show(to);
  try{const r=await fetch(pageURL(key)+'/blocks/'+encodeURIComponent(id)+'/align',{...same,method:'PUT',body:JSON.stringify({align:to})});if(!r.ok)throw new Error(String(r.status));}
  catch(e){show(before);toast(e.message==='403'?TX.msg.mayNotChangePage:TX.msg.notAligned);}
}
async function moveBlockTo(key,id,after){
  const d=D[key],before=d.blocks.slice(),k=d.blocks.findIndex(x=>x.id===id);if(k<0)return;
  const [b]=d.blocks.splice(k,1);d.blocks.splice(after?d.blocks.findIndex(x=>x.id===after)+1:0,0,b);syncBlocks(d);render();
  try{const r=await fetch(pageURL(key)+'/blocks/'+encodeURIComponent(id)+'/move',{...same,method:'POST',body:JSON.stringify({after})});if(!r.ok)throw new Error(String(r.status));}
  catch(e){d.blocks=before;syncBlocks(d);render();toast(e.message==='403'?TX.msg.mayNotChangePage:TX.msg.blockNotMoved);}
}
/* Leaving the page saves what is not saved yet. */
const flushEditors=()=>Object.values(EDS).forEach(e=>e.ed.flush());
document.addEventListener('visibilitychange',()=>{if(document.visibilityState==='hidden')flushEditors();});
addEventListener('pagehide',flushEditors);
/* The versions hold what was taken out, so they are for whoever may edit the page (ADR-29). */
function versionsHtml(d){
  if(!d.canEdit)return `<p class="text-muted-foreground text-xs">${TX.ed.versionsForEditors}</p>`;
  if(!d.versions)return `<p class="text-muted-foreground text-xs">${TX.ed.loading}</p>`;
  if(!d.versions.length)return `<p class="text-muted-foreground text-xs">${TX.ed.noChanges}</p>`;
  /* A change by an agent says so (ADR-33). */
  return factList(d.versions.map(v=>[v.at,`${v.who}${v.ai?' '+TX.ed.ai:''} · #${v.block} ${v.deleted?TX.ed.deleted:v.excerpt||TX.ed.emptyVersion}${v.origin?` <span class="text-muted-foreground" data-origin>· ${v.origin}</span>`:''}`]));
}
/* Where a version came from (ADR-22, T-41): a copy names its source and version, moved text where it went; the pages the
   viewer sees are links with their titles, the server already took out the others. */
function originHtml(v){
  if(!v.origin)return '';
  let out=esc(v.origin);
  for(const p of v.places||[]){const [sid,blk]=p.ref.split('#');
    out=out.split(esc(p.ref)).join(`<a class="font-medium underline underline-offset-4" href="/o/${esc(sid)}${blk?'#'+esc(blk):''}">${esc(p.title)}${blk?' #'+esc(blk):''}</a>`);}
  return out;
}
/* Marked text in the editor (ADR-22): Copy puts it on the clipboard as plain text with no tie; Embed makes it a part, or
   finds the part it already is, and puts its address on the clipboard, to paste where it should show. */
async function markOrCopy(e,embed,name=''){
  const put=(text,said,origin)=>(origin?clipWrite(text,origin):navigator.clipboard?navigator.clipboard.writeText(text):Promise.reject()).then(()=>toast(said),()=>toast(text));
  /* The origin is taken once the copy saved the page, so it names the blocks as they are stored. */
  if(!embed){const text=await e.ed.copySelection();put(text,TX.ed.copiedText,e.ed.copyOrigin());return;}
  const r=await e.ed.markSelection(name);
  if(r.error){toast(r.error);return;}
  window.lastMarked=r;put(location.origin+r.url,TX.ed.addressCopied);
}
/* clipWrite puts a text on the clipboard, with where it came from beside it when known (T-41): a paste into a page notes
   that in the version, and the copy stays a copy. The origin goes only through a copy event of the page itself. */
/* The clipboard format of the origin of a copy (T-41), the same as ORIGIN of the editor (web/editor/src/blocks.js). Known
   here, not taken from the editor: the editor loads when the page is idle, and a copy while reading before that carried
   no origin (PR #205, 2026-11-24). */
const CLIP_ORIGIN='application/x-underdoc-origin';
function clipWrite(text,origin){
  const ORIGIN=CLIP_ORIGIN;
  let done=false;
  const on=ev=>{if(!ev.clipboardData)return;ev.udOwn=true;ev.clipboardData.setData('text/plain',text);
    if(origin)ev.clipboardData.setData(ORIGIN,JSON.stringify({...origin,text}));ev.preventDefault();done=true;};
  document.addEventListener('copy',on,true);
  try{document.execCommand('copy');}catch(x){}
  document.removeEventListener('copy',on,true);
  return done?Promise.resolve():(navigator.clipboard?navigator.clipboard.writeText(text):Promise.reject());
}
/* Copying while reading a page of the database carries where it came from (T-41), when the marked text lies in its
   blocks only: the page and its blocks beside the text, as the editor does. The text and its HTML are the browser's. */
document.addEventListener('copy',ev=>{
  const ORIGIN=CLIP_ORIGIN,sel=getSelection();
  if(ev.defaultPrevented||!ev.clipboardData||!sel||sel.isCollapsed||!sel.rangeCount)return;
  const r=sel.getRangeAt(0),inBlock=n=>{const x=n&&(n.nodeType===1?n:n.parentElement);return x&&x.closest('[data-block][data-page]');};
  if(!inBlock(r.startContainer)||!inBlock(r.endContainer))return;
  const blocks=[...document.querySelectorAll('[data-block][data-page]')].filter(b=>r.intersectsNode(b)),page=blocks.length&&blocks[0].dataset.page;
  if(!page||blocks.some(b=>b.dataset.page!==page))return;
  const text=sel.toString(),box=document.createElement('div');box.append(r.cloneContents());
  ev.clipboardData.setData('text/plain',text);ev.clipboardData.setData('text/html',box.innerHTML);
  ev.clipboardData.setData(ORIGIN,JSON.stringify({page,blocks:blocks.map(b=>b.dataset.block),text}));ev.preventDefault();
});
/* The placeholder of something deleted everywhere (ADR-22): restoring it brings every use back; keeping a copy writes it
   into the page that embeds it. Every open page of the database draws again. */
async function removedAct(id,what,page){
  try{const r=await fetch('/api/removed/'+encodeURIComponent(id)+'/'+what,{...same,method:'POST',...(page?{body:JSON.stringify({page})}:{})});if(!r.ok)throw new Error(String(r.status));
    toast(what==='restore'?TX.msg.backEverywhere:TX.msg.copyHere);}
  catch(e){toast(e.message==='403'?TX.msg.mayNotChangePage:TX.msg.didNotWork);return;}
  reloadDoc(...openDocs());
}
function toast(text){S.toast=text;render();setTimeout(()=>{S.toast='';render();},2600);}
window.UDToast=toast;
/* After a switch of who writes a place (T-187) every open page of the database loads again: what holds below changed too. */
window.UDReloadDocs=()=>{reloadDoc(...openDocs());render();};
/* The pages of the database loaded so far, but those in the editor. */
const openDocs=()=>Object.keys(D).filter(k=>D[k].db&&D[k].loaded&&!EDS[k]);
/* A fetch of a page is an opening in the log of access, so a reload fetches nothing by itself (B-57): it marks what is
   stale, and the render loads what stands before the person. The rest loads when they turn to it. */
function reloadDoc(...keys){
  for(const k of keys)if(D[k]){D[k].stale=true;D[k].loaded=false;}
  /* What is in view loads at once and draws itself when it is there. */
  loadStale();
}
/* The stale documents that stand before the person: the active tab of each window drawn, and the overview of a space. */
function staleInView(){
  if(document.hidden)return [];
  const shown=[...document.querySelectorAll('[data-overview]')].map(n=>n.dataset.overview);
  for(const n of document.querySelectorAll('#root [data-win]')){const w=n.getClientRects().length&&S.wins[+n.dataset.win];if(w&&w.tabs[w.a])shown.push(w.tabs[w.a].d);}
  return [...new Set(shown)].filter(k=>D[k]&&D[k].stale&&!D[k].loading);
}
/* The load starts at once: between the mark going and the load standing as under way, a second redraw would take the old
   blocks for the current ones. A load that failed is not asked again, as its mark is gone. */
function loadStale(){for(const k of staleInView())loadDoc(k);}
document.addEventListener('visibilitychange',()=>{if(!document.hidden)loadStale();});
const pageURL=id=>'/api/pages/'+encodeURIComponent(D[id].sid);
async function loadVersions(id){
  if(!D[id].canEdit)return;
  try{const r=await fetch(pageURL(id)+'/versions',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    D[id].versions=(await r.json()).map(v=>({at:when(v.at),who:esc(v.who),block:esc(v.block),deleted:!!v.deleted,excerpt:esc(v.excerpt),ai:!!v.ai,origin:originHtml(v)}));}
  catch(e){D[id].versions=[];}
  render();
}
const gearOpen=id=>S.wins.some(w=>w.tabs.some(t=>t.d===id&&t.gear));
/* A new page lands in the collection, folder or page it was made in, and opens in the editor, ready to write. */
/* A page made elsewhere below parent (the import of a table, exchange.js): into the tree, and opened. */
function openMade(parent,node){
  if(!D[parent]||!node||!node.id)return;
  node.t='page';node.owner=S.user.name;node.mine=true;const id=addNode(node);D[id].canEdit=true;D[id].canComment=true;
  D[parent].kids.push(id);S.tog[parent]=true;rebuildPlaces();openDoc(id);S.just=id;render();
}
/* A folder made elsewhere below parent with what it holds (the import of a zip, exchange.js): into the tree, and opened. */
function openMadeTree(parent,node){
  if(!D[parent]||!node||!node.id)return;
  const id=addNode(node);D[parent].kids.push(id);S.tog[parent]=true;S.tog[id]=true;rebuildPlaces();S.just=id;render();
}
async function createPage(parent,title,template){
  try{const r=await fetch('/api/pages',{...same,method:'POST',body:JSON.stringify({title,parent:D[parent].sid,template:template||''})});if(!r.ok)throw new Error(String(r.status));
    const node=await r.json();node.t='page';node.owner=S.user.name;node.mine=true;const id=addNode(node);D[id].canEdit=true;D[id].canComment=true;
    D[id].loaded=true;D[id].blocks=[];D[id].by=esc(S.user.name);D[id].created='today';D[id].path=DM.inDatabase;syncBlocks(D[id]);delete D[id].html;
    /* A page from a template has blocks already: they are read from the server before it is written. */
    if(template){D[id].loaded=false;delete D[id].blocks;await loadDoc(id);}
    D[parent].kids.push(id);S.tog[parent]=true;rebuildPlaces();openDoc(id);S.just=id;
    const w=S.wins[S.focus],t=w&&w.tabs[w.a];if(t&&t.d===id)setEdit(t,true);
    S.focusNext={d:id};render();}
  catch(e){toast(e.message==='403'?TX.msg.mayNotAddPages:TX.msg.pageFailed);}
}

/* Comments on pages of the database (ADR-18, ADR-20): on the whole page or on one block through its ID, with replies one
   level deep. Whoever sees the page reads them; whoever may comment adds some; each author changes and deletes their own;
   a thread is resolved by its author or by whoever may edit. A block that is gone keeps its comments. The text is plain:
   it is escaped here, never rendered. Made-up documents keep their made-up comments (cmtHtml). */
/* Pages of the folder source keep no comments: they are files, read only. Their speech bubble is greyed and says so,
   instead of taking comments that are never kept (2026-11-09). */
const fromSource=id=>{const d=D[id];return !!(d&&d.real&&!d.db&&!d.blocks);};
const cmtShown=id=>{const d=D[id];return d.blocks?!!d.canComment||cmtCount(d)>0:accOf(id)!=='read'&&!d.tool&&!d.folder&&!fromSource(id);};
const cmtCount=d=>d.blocks?d.ncmt||0:(d.comments||[]).length;
const cmtURL=id=>'/api/comments/'+encodeURIComponent(id);
function blockLabel(b){const s=(b.draft!==undefined?b.draft:b.raw||'').replace(/::embed\{ref="([^"]+)"\}/g,(m,ref)=>TX.cm.embedded(ref)).replace(/[#>*_`|~\[\]()-]+/g,' ').replace(/\s+/g,' ').trim();return s.slice(0,60)||TX.cm.emptyBlock;}
function sortCmts(d){d.cmts.sort((x,y)=>(x.parent||x.id)-(y.parent||y.id)||(x.parent?1:0)-(y.parent?1:0)||x.id-y.id);}
/* Open comments count by block, as /api/doc counts them: a resolved thread counts no more, its replies neither. */
function recount(d){
  const res={},n={};d.cmts.forEach(c=>{if(!c.parent)res[c.id]=!!c.resolved;});
  d.cmts.forEach(c=>{if(!res[c.parent||c.id])n[c.block]=(n[c.block]||0)+1;});
  d.ncmt=Object.values(n).reduce((s,x)=>s+x,0);(d.blocks||[]).forEach(b=>{b.cmts=n[b.id]||0;});
}
async function loadComments(key){
  const d=D[key];if(!d||!d.sid||d.cmtLoading)return;d.cmtLoading=true;
  try{const r=await fetch(pageURL(key)+'/comments',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    const a=await r.json();d.cmts=a.comments;d.canComment=!!a.canComment;sortCmts(d);recount(d);}
  catch(e){d.cmts=d.cmts||[];toast(TX.msg.commentsFailed);}
  d.cmtLoading=false;render();
  /* The drawer opened while its comments were loading: its field takes the typing once it is there. */
  if(S.cmtFocus!==undefined&&S.cmtFocus!==null){const f=document.querySelector(`[data-addcmt="${S.cmtFocus}"]`);S.cmtFocus=null;if(f)f.focus();}
}
const cmtFailed=(e,what)=>toast(e.message==='403'?TX.msg.readNotComment:e.message==='409'?TX.msg.commentReplied:e.message==='400'?TX.msg.commentLength:what);
async function postComment(key,block,body,parent){
  const d=D[key];
  try{const r=await fetch(pageURL(key)+'/comments',{...same,method:'POST',body:JSON.stringify({block:block||'',body,parent:parent||0})});if(!r.ok)throw new Error(String(r.status));
    d.cmts=d.cmts||[];d.cmts.push(await r.json());sortCmts(d);recount(d);return true;}
  catch(e){cmtFailed(e,TX.cm.notSaved);return false;}
}
async function changeComment(key,id,patch){
  const d=D[key];
  try{const r=await fetch(cmtURL(id),{...same,method:'PATCH',body:JSON.stringify(patch)});if(!r.ok)throw new Error(String(r.status));
    const c=await r.json(),k=d.cmts.findIndex(x=>x.id===id);if(k>=0)d.cmts[k]=c;recount(d);render();return true;}
  catch(e){cmtFailed(e,TX.cm.notChanged);return false;}
}
async function removeComment(key,id){
  const d=D[key];
  try{const r=await fetch(cmtURL(id),{...same,method:'DELETE'});if(!r.ok)throw new Error(String(r.status));
    d.cmts=d.cmts.filter(x=>x.id!==id&&x.parent!==id);recount(d);render();}
  catch(e){cmtFailed(e,TX.cm.notDeleted);}
}
/* A comment is an entry of C22's timeline: who and when in its head, the text, what it can do below; a reply is an entry of
   the timeline inside its comment, a resolved thread data-state="done" with a badge. */
function cmtRowHtml(d,c,t,i,reply,replies=''){
  const IC={cmtreply:'back',cmtres:'check',cmtedit:'pencil',cmtdel:'trash'};
  const B=(act,label)=>`<button type="button" class="btn" data-variant="ghost" data-size="xs" data-act="${act}" data-w="${i}" data-id="${c.id}">${icon(IC[act])}${label}</button>`,acts=[],done=!reply&&!!c.resolved;
  const C_=TX.cm;
  if(!reply&&d.canComment&&!c.resolved)acts.push(B('cmtreply',C_.reply));
  if(!reply&&c.canResolve)acts.push(B('cmtres',c.resolved?C_.reopen:C_.resolve));
  if(c.mine&&d.canComment)acts.push(B('cmtedit',C_.edit),B('cmtdel',t.cdel===c.id?C_.askDelete:C_.remove));
  return `<li data-cmt="${c.id}"${done?' data-state="done"':''}><header><b>${esc(c.who)}</b><time>${when(c.at)}${c.edited?' '+C_.edited:''}</time>${done?`<span class="badge" data-variant="outline">${C_.resolved}</span>`:''}</header>
    ${t.cedit===c.id?`<input class="input" data-size="sm" data-editcmt="${i}" data-id="${c.id}" data-keep="editcmt:${c.id}" value="${esc(c.body)}" maxlength="10000" aria-label="${C_.change}">`:`<p>${esc(c.body)}</p>`}
    ${done?`<p>${C_.resolvedBy(esc(c.resolvedBy),when(c.resolved))}</p>`:''}${acts.length?`<div class="flex flex-wrap gap-1">${acts.join('')}</div>`:''}${replies}</li>`;
}
function dbCmtHtml(t,i){
  const C_=TX.cm,key=t.d,d=D[key],head=`${icon('chat')}${C_.title}`;
  if(!d.cmts){S.cmtFocus=i;if(!d.cmtLoading)setTimeout(()=>loadComments(key));return drawer(C_.title,head,hint(TX.ed.loading),'cmt',i);}
  const sel=t.cb||'',blk=sel&&d.blocks.find(b=>b.id===sel),label=k=>{if(!k)return C_.wholePage;const b=d.blocks.find(x=>x.id===k);return b?blockLabel(b):C_.gone;};
  const tops=d.cmts.filter(c=>!c.parent),thread=c=>{const rs=d.cmts.filter(r=>r.parent===c.id).map(r=>cmtRowHtml(d,r,t,i,true)).join('');
    const field=t.creply===c.id?`<input class="input" data-size="sm" data-replycmt="${i}" data-id="${c.id}" data-keep="replycmt:${c.id}" placeholder="${C_.replyHint}" maxlength="10000" aria-label="${C_.reply}">`:'';
    return cmtRowHtml(d,c,t,i,false,(rs?`<ol class="timeline" data-size="sm">${rs}</ol>`:'')+field);};
  const list=tops.filter(c=>c.block===sel).map(thread).join(''),here=list?`<ol class="timeline" data-size="sm">${list}</ol>`:hint(C_.none);
  const add=d.canComment&&(!sel||blk)?`<div class="input-group"><input class="input" data-addcmt="${i}" data-keep="addcmt:${i}:${key}:${sel}" placeholder="${C_.writeHint}" maxlength="10000" aria-label="${C_.write}"></div>`:'';
  const why=!d.canComment?hint(C_.readOnly):sel&&!blk?hint(C_.blockGone):'';
  const pos=k=>!k?-1:(x=>x<0?1e9:x)(d.blocks.findIndex(b=>b.id===k));
  const rest=[...new Set(tops.map(c=>c.block))].filter(k=>k!==sel).sort((x,y)=>pos(x)-pos(y)).map(k=>cmtGo(i,k,label(k),`${k?'#'+esc(k)+' · ':''}${d.cmts.filter(c=>c.block===k).length}`)).join('');
  return drawer(C_.title,head,`<h3 data-cfor><span>${esc(label(sel))}</span>${sel?` <small>#${esc(sel)}</small>`:''}</h3>${here}${add}${why}
    ${rest?`<h3>${C_.elsewhere}</h3><div class="item-group" role="list">${rest}</div>`:''}${sel?'':hint(C_.perBlock)}`,'cmt',i);
}
function cmtAct(act,t,i,id){
  const key=t.d,c=(D[key].cmts||[]).find(x=>String(x.id)===String(id));if(!c)return;
  if(act==='cmtreply'){t.creply=t.creply===c.id?null:c.id;render();const f=document.querySelector(`[data-replycmt="${i}"]`);if(f)f.focus();return;}
  if(act==='cmtedit'){t.cedit=c.id;render();const f=document.querySelector(`[data-editcmt="${i}"]`);if(f){f.focus();f.select();}return;}
  if(act==='cmtres'){changeComment(key,c.id,{resolved:!c.resolved});return;}
  /* Deleting asks in place: the first click turns the button into the question, the second deletes. */
  if(t.cdel!==c.id){t.cdel=c.id;render();return;}
  t.cdel=null;removeComment(key,c.id);
}
/* Enter sends what was written in the drawer of a page of the database, Escape leaves a reply or a change. A field that
   could not be sent keeps its text. */
function cmtKey(x,e){
  const ds=x&&x.dataset;if(!ds)return false;
  const field=ds.addcmt!==undefined?'addcmt':ds.replycmt!==undefined?'replycmt':ds.editcmt!==undefined?'editcmt':null;if(!field)return false;
  const i=+ds[field],t=at(i);if(!t||!t.d||!D[t.d].blocks)return false;
  if(e.key==='Escape'){e.preventDefault();t.creply=null;t.cedit=null;render();return true;}
  if(e.key!=='Enter')return false;
  e.preventDefault();const v=x.value.trim();if(!v)return true;
  const typed=x.value,again=()=>document.querySelector(`[data-${field}="${i}"]`)||document.querySelector(`[data-addcmt="${i}"]`);
  /* What was sent leaves its field before the redraw, which keeps what stands in it (data-keep, T-180). */
  const done=ok=>{if(ok){if(field==='replycmt')t.creply=null;if(field==='editcmt')t.cedit=null;const sent=again();if(sent&&sent.value===typed)sent.value=sent.defaultValue;}render();const f=again();if(f){if(!ok)f.value=typed;f.focus();}};
  if(field==='editcmt')changeComment(t.d,+ds.id,{body:v}).then(done);
  else postComment(t.d,field==='addcmt'?(t.cb||''):'',v,field==='replycmt'?+ds.id:0).then(done);
  return true;
}
/* Speech bubbles beside the blocks of a page of the database in reading mode, one per block, with its open comments. */
function dbBubbles(art,i,t){
  const d=D[t.d];
  /* Not the marker lines of the editor, which are wrappers of its blocks as well. A card of the quick notes has none: in a grid a bubble beside it would lie on the next card; its handle has Comment
     with the count. */
  art.querySelectorAll('[data-block]:not(.cm-ud-marker, .card)').forEach(el=>{if(el.closest('.editor-embed'))return;const b=d.blocks.find(x=>x.id===el.dataset.block);if(!b)return;const cnt=b.cmts||0;
    if(!cnt&&!d.canComment)return;
    if(t.cmt&&t.cb===b.id)commentFocus(el);
    el.classList.add('comment-anchor');
    el.append(bubble(i,b.id,blockLabel(b),cnt,cnt?TX.cm.openOnBlock(cnt):TX.cm.onBlock));});
}
/* The element whose comments the drawer shows is C22's .comment-anchor[data-comment-focus]. */
function commentFocus(el){el.dataset.commentFocus='';}
/* C22's comment bubble: a ghost icon button, the last child of its .comment-anchor, the count as data-count; faint until
   hovered (and on a touch screen), clear when there are comments. */
function bubble(i,id,label,cnt,title){
  const b=document.createElement('button');b.type='button';b.className='btn';b.dataset.variant='ghost';b.dataset.size='icon-xs';b.dataset.comment='';
  b.dataset.act='cblk';b.dataset.w=i;b.dataset.id=id;b.dataset.l=label;if(cnt)b.dataset.count=cnt;b.title=title;b.setAttribute('aria-label',title);b.innerHTML=icon('chat');
  return b;
}
/* Opens the comments of the focused window on one block of a page; a menu of the block in reading mode calls it. */
function commentOn(docKey,blockId){
  const d=D[docKey];if(!d)return;
  let t=at(S.focus);if(!t||t.d!==docKey){openDoc(docKey);t=at(S.focus);}if(!t)return;
  const b=d.blocks&&d.blocks.find(x=>x.id===blockId);
  t.cmt=true;t.gear=false;t.cb=blockId||null;t.cbl=b?blockLabel(b):blockId;t.creply=null;t.cedit=null;render();
  const f=document.querySelector(`[data-addcmt="${S.focus}"]`);if(f)f.focus();
}

/* Lines and spaces. In nav2 they are the user's own and stay in this browser; in a collection of the database they are
   objects, shared like everything in it (2026-11-08). */
const decoId=()=>'d'+Date.now().toString(36)+Math.random().toString(36).slice(2,6);
function decoDoc(id,kind){D[id]=fill({t:kind,n:kind==='line'?DM.line:DM.space,kids:[],path:'',by:'',ch:'',vis:''});return id;}
async function addDivider(kind,cont,after){
  if(!canPlace(cont))return;
  const list=D[cont].kids,k=after?list.indexOf(after)+1:0;
  if(!D[cont].db){list.splice(k,0,decoDoc(decoId(),kind));rebuildPlaces();return;}
  /* After what is being placed already, as a sort's moves (inOrder): the line goes where the entries are shown. */
  return inOrder(async()=>{try{const r=await fetch('/api/dividers',{...same,method:'POST',body:JSON.stringify({kind,parent:D[cont].sid,after:after?D[after].sid:''})});if(!r.ok)throw new Error(String(r.status));
    const id=addNode(await r.json());list.splice(after?list.indexOf(after)+1:0,0,id);rebuildPlaces();render();}
  catch(e){toast(e.message==='403'?TX.msg.mayNotChangeColl:TX.msg.notAdded(TYPE[kind][1]));}});
}
async function removeDivider(id){
  const i=C.findIndex(c=>c.id===id);
  if(i>=0){C.splice(i,1);delete D[id];return;}
  const list=parentList(id),k=list.indexOf(id);
  if(D[id].db){try{const r=await fetch('/api/objects/'+encodeURIComponent(D[id].sid),{...same,method:'DELETE'});if(!r.ok)throw new Error(String(r.status));}
    catch(e){toast(e.message==='403'?TX.msg.mayNotChangeColl:TX.msg.notRemoved(D[id].n));return;}}
  if(k>=0)list.splice(k,1);rebuildPlaces();render();
}
/* A 409 of a move (N16): 'moved' where someone moved it elsewhere meanwhile, told by the code of the answer, not its
   words, else what the server says (try again, a file open over Samba). */
async function movedAway(r){let a={};try{a=await r.json()||{};}catch(e){}return a.code==='moved_elsewhere'?'moved':UDI18n.said(a.error)||'409';}
/* Why the server refused, where it says more than that others may not change it. */
async function refusal(r){try{const m=UDI18n.said((await r.json()).error||'');return m.includes(': ')?m.slice(m.indexOf(': ')+2):'';}catch(e){return '';}}
/* from is where this view showed the entry (B-15): if someone moved it meanwhile, the server changes nothing and says so
   (409), instead of taking a reordering here for a move back. */
async function moveObject(id,cont,after,undo,from){
  try{const r=await fetch('/api/objects/'+encodeURIComponent(D[id].sid)+'/move',{...same,method:'POST',body:JSON.stringify({parent:cont?D[cont].sid:'',after:after?D[after].sid:'',from})});
    if(!r.ok)throw new Error(r.status===403&&await refusal(r)||r.status===409&&await movedAway(r)||String(r.status));return true;}
  catch(e){undo();toast(e.message==='403'?TX.msg.mayNotChange:e.message==='moved'?TX.msg.movedMeanwhile:/^\d+$/.test(e.message)?TX.msg.notMovedThere:e.message);return false;}
}
/* A copy lands right after what it copies, or where a drop with Ctrl puts it. In the database the server copies the
   whole tree; made-up content is copied here. Only the top copy says it is one. */
function copyLocal(id){const n='k'+(++S.newN),d=D[id];D[n]={...d,kids:d.kids.map(copyLocal)};return n;}
/* After what is being placed already (inOrder), so the copy lands after the entry where it is shown. */
function copyTo(ids,p,after){return inOrder(()=>copyNow(ids,p,after));}
async function copyNow(ids,p,after){
  let prev=after,done=true;
  for(const id of ids){
    let n;
    if(D[id].db){try{const r=await fetch('/api/objects/'+encodeURIComponent(D[id].sid)+'/copy',{...same,method:'POST',body:JSON.stringify({parent:p?D[p].sid:'',after:prev?D[prev].sid:''})});if(!r.ok)throw new Error(String(r.status));n=addNode(await r.json());}
      catch(e){toast(e.message==='403'?TX.msg.mayNotAdd:TX.msg.notCopied);done=false;break;}}
    else{n=copyLocal(id);D[n].n=D[id].n+' (copy)';}
    if(p){const L=D[p].kids;L.splice(prev?L.indexOf(prev)+1:0,0,n);S.tog[p]=true;}
    else C.splice(prev?C.findIndex(c=>c.id===prev)+1:0,0,asTop({id:n,i:D[n].private?'lock':D[n].i||'folder'}));
    prev=n;S.just=n;
  }
  rebuildPlaces();render();return done;
}
/* Deleting takes an entry out of every list, and every window showing it or something below it lets go of it. Its data
   stay, marked, so the made-up content that points at it does not break, and a restore draws it anew. */
function dropLocal(id){
  const gone=[],walk=x=>{gone.push(x);(D[x].kids||[]).forEach(walk);};walk(id);
  const list=parentList(id),k=list.indexOf(id);if(k>=0)list.splice(k,1);
  for(let i=C.length-1;i>=0;i--)if(gone.includes(C[i].id))C.splice(i,1);
  gone.forEach(x=>{D[x].gone=true;delete S.open[x];delete S.pin[x];});
  S.wins.forEach(w=>{w.hist=(w.hist||[]).filter(x=>!gone.includes(x));
    for(let j=w.tabs.length-1;j>=0;j--){if(!gone.includes(w.tabs[j].d))continue;if(w.tabs[j].general)fallback(w);else{w.tabs.splice(j,1);if(w.a>=j&&w.a>0)w.a--;}}});
  compact();S.sel=null;rebuildPlaces();
}
const trashOpen=()=>S.wins.some(w=>w.tabs.some(t=>t.d==='trash:'));
/* What happens where something in use goes (ADR-22): for each thing, delete it everywhere (a placeholder says who removed
   it), a copy in every use, or a new master among the uses one may change. Nothing is chosen in advance, and nothing goes
   before each thing has its way; Keep it gives up. With more than one, "The same for all" takes the choice of the first. */
function askWays(items){
  return new Promise(resolve=>{S.ways={items:items.map(x=>({...x,way:'',master:''})),same:false,resolve};render();});
}
function endWays(ok){
  const w=S.ways;if(!w)return;S.ways=null;render();
  w.resolve(ok?Object.fromEntries(w.items.map(x=>[x.ref,x.way==='master'?{way:'master',master:x.master}:{way:x.way}])):null);
}
function setWay(k,way,master){
  const w=S.ways;if(!w)return;
  const put=x=>{if(way==='master'){if(!x.uses.some(u=>u.canEdit&&u.page+'#'+u.block===master))return;x.master=master;}else x.master='';x.way=way;};
  if(w.same)w.items.forEach(put);else put(w.items[k]);render();
}
function wayLabel(ref){
  const [sid,t='']=ref.split('#'),k=Object.keys(D).find(x=>D[x].sid===sid),page=k?plain(D[k].n):TX.ways.aPage;
  if(!t)return TX.ways.thePage(page);const [b,s]=t.split('.');
  return s==='section'?TX.ways.section(b,page):s?TX.ways.part(t,page):TX.ways.block(b,page);
}
function waysHtml(){
  const w=S.ways;if(!w)return '';
  const ready=w.items.every(x=>x.way&&(x.way!=='master'||x.master)),hidden=w.items.some(x=>x.uses.some(u=>!u.canEdit)||x.hidden);
  /* C22's card over the workspace, as the editing block of C22 shows it (a dialog would fade in again with every render):
     a heading, one section per thing with its ways as buttons that stay pressed and the new master as a select, "The
     same for all", then Delete or Keep it. */
  const btn=(attrs,label,v='outline')=>`<button type="button" class="btn" data-variant="${v}" data-size="xs" ${attrs}>${label}</button>`;
  return `<section class="card fixed left-1/2 top-1/2 z-50 w-full max-w-lg max-h-full -translate-x-1/2 -translate-y-1/2 overflow-y-auto shadow-lg" role="dialog" data-ways aria-labelledby="ways-h">
    <header><h3 id="ways-h" class="text-muted-foreground text-xs font-semibold tracking-wider uppercase">${TX.ways.title}</h3><p class="text-muted-foreground text-sm">${TX.ways.choose}${hidden?TX.ways.hidden:''}</p></header>
    <section class="flex flex-col gap-4">${w.items.map((x,k)=>{const can=x.uses.filter(u=>u.canEdit);
      return `<div class="flex flex-col gap-1.5 border-t pt-3" data-wayitem="${k}"><h4 class="font-semibold">${esc(wayLabel(x.ref))}</h4><p class="text-muted-foreground text-sm">${TX.ways.usedIn([...x.uses.map(u=>esc(u.title)),...(x.hidden?[TX.ways.unseen(x.hidden)]:[])].join(', '))}</p>
        <div class="flex flex-wrap items-center gap-1.5">${btn(`data-act="way" data-k="${k}" data-way="everywhere" aria-pressed="${x.way==='everywhere'}"`,TX.ways.everywhere)}${btn(`data-act="way" data-k="${k}" data-way="copies" aria-pressed="${x.way==='copies'}"`,TX.ways.copies)}
        <select class="select" data-size="sm" data-wmaster="${k}" aria-label="${TX.ways.master}"${can.length&&!x.ref.endsWith('#')&&x.ref.includes('#')?'':` disabled title="${TX.ways.noUse}"`}><option value="">${TX.ways.masterIn}</option>${can.map(u=>`<option value="${u.page}#${u.block}"${x.way==='master'&&x.master===u.page+'#'+u.block?' selected':''}>${esc(u.title)}</option>`).join('')}</select></div></div>`;}).join('')}
    ${w.items.length>1?`<label class="label"><input class="input" type="checkbox" data-wsame${w.same?' checked':''}> ${TX.ways.same}</label>`:''}</section>
    <footer class="flex gap-2">${btn(`data-act="waysgo"${ready?'':` disabled title="${TX.ways.needWay}"`}`,TX.ways.remove,'destructive').replace('data-size="xs"','data-size="sm"')}${btn(`data-act="waysno"`,TX.ways.keep,'outline').replace('data-size="xs"','data-size="sm"')}</footer></section>`;
}
async function deleteObject(id){
  const d=D[id];if(!d)return;
  if(d.db){try{let r=await fetch('/api/objects/'+encodeURIComponent(d.sid),{...same,method:'DELETE'});
      /* What of it is embedded elsewhere is gone through one by one, with the same for all (ADR-22). */
      if(r.status===409){const ways=await askWays((await r.json()).inUse||[]);if(!ways){toast(TX.msg.nothingDeleted);return;}
        r=await fetch('/api/objects/'+encodeURIComponent(d.sid),{...same,method:'DELETE',body:JSON.stringify({ways})});}
      if(!r.ok)throw new Error(r.status===403&&await refusal(r)||String(r.status));}
    catch(e){toast(e.message==='403'?TX.msg.mayNotDelete:/^\d+$/.test(e.message)?TX.msg.notDeleted:e.message);return;}}
  dropLocal(id);toast(d.db?TX.msg.inTrash(plain(d.n)):TX.msg.deleted(plain(d.n)));if(d.db&&trashOpen())loadTrash();
}
/* The trash is a page of the window: what the viewer deleted, and what was theirs, newest first, each with where it lay.
   Restore puts it back there, at the end; deleting for good asks in place as well. */
TYPE.trash=['trash',TX.types.trash];
D['trash:']=fill({t:'trash',n:TX.trash.title,w:'wide',tool:true,path:TX.trash.path,place:TX.trash.place,by:'',ch:'',vis:TX.trash.only,
  get stat(){return S.trash?TX.trash.entries(S.trash.length):TX.trash.loading;},
  get html(){const T=TX.trash,L=S.trash;if(!L)return `<p class="text-muted-foreground text-sm">${T.loading}</p>`;if(!L.length)return `<p class="text-muted-foreground text-sm">${T.empty}</p>`;
    return `<p class="text-muted-foreground text-sm">${T.intro}</p>
      <p class="flex flex-wrap items-center gap-2">${S.trashAsk==='all'?`<input class="input" data-keep="trconfirm-all" data-trconfirm="all" aria-label="${T.typeToEmpty}" placeholder="${T.typeToEmpty}">`:''}<button type="button" class="btn" data-variant="outline" data-size="xs" data-act="trempty" aria-pressed="${S.trashAsk==='all'}">${icon('trash')}${S.trashAsk==='all'?T.emptyGood:T.emptyIt}</button></p>
      <div class="table-container"><table class="table"><tr><th>${T.name}</th><th>${T.where}</th><th>${T.deleted}</th><th>${T.by}</th><th></th></tr>${L.map(x=>`<tr data-trash="${x.id}"><td>${x.n}</td><td>${x.place||T.place}${x.placeGone?T.inTrash:''}</td><td>${x.at}</td><td>${x.who}</td>
        <td><button type="button" class="btn" data-variant="outline" data-size="xs" data-act="trrestore" data-id="${x.id}"${x.placeGone?` title="${T.placeGone}"`:''}>${icon('back')}${T.restore}</button> ${x.purge?`<button type="button" class="btn" data-variant="outline" data-size="xs" data-act="trpurge" data-id="${x.id}" aria-pressed="${S.trashAsk===x.id}">${icon('trash')}${S.trashAsk===x.id?T.purgeAsk:T.purge}</button>`:''}</td></tr>${x.purge&&S.trashAsk===x.id?`<tr data-trask="${x.id}"><td colspan="5"><input class="input" data-keep="trconfirm-${x.id}" data-trconfirm="${x.id}" aria-label="${T.typeName}" placeholder="${T.typeNameHint(x.n)}"></td></tr>`:''}`).join('')}</table></div>`;}});
/* The list of problems is a page of the window as well: what does not resolve in the pages one sees, and what the folder
   source ran into (M-3). A broken reference is a visible error, never a silent gap. */
TYPE.problems=['info',TX.types.problems];
D['problems:']=fill({t:'problems',n:TX.probs.title,w:'wide',tool:true,path:TX.probs.path,place:TX.trash.place,by:'',ch:'',vis:TX.probs.only,
  get stat(){const P=S.problems;return P?TX.probs.count(P.db.length+P.src.length+P.rules.length):TX.trash.loading;},
  get html(){const T=TX.probs,P=S.problems;if(!P)return `<p class="text-muted-foreground text-sm">${TX.trash.loading}</p>`;
    if(!P.db.length&&!P.src.length&&!P.rules.length)return `<p class="text-muted-foreground text-sm">${T.none}</p>`;
    const where=x=>SID[x.page]&&D[SID[x.page]]?`<button type="button" class="btn" data-variant="outline" data-size="xs" data-act="open" data-id="${SID[x.page]}">${icon('page')}${x.title}</button>`:`<a href="/o/${x.page}">${x.title}</a>`;
    return `<p class="text-muted-foreground text-sm">${T.intro}</p>
      ${P.db.length?`<h2>${T.pages}</h2><div class="table-container"><table class="table"><tr><th>${T.page}</th><th>${T.block}</th><th>${T.reference}</th><th>${T.why}</th></tr>${P.db.map(x=>`<tr data-problem="${x.page}#${x.block}"><td>${where(x)}</td><td>#${x.block}</td><td><code>${x.ref}</code></td><td>${x.why}</td></tr>`).join('')}</table></div>`:''}
      ${window.UDKinds?UDKinds.problemsHtml(P.rules,where):''}
      ${P.src.length?`<h2>${T.source}</h2><div class="table-container"><table class="table"><tr><th>${T.file}</th><th>${T.problem}</th></tr>${P.src.map(x=>`<tr><td>${x.source}</td><td>${x.message}</td></tr>`).join('')}</table></div>`:''}
      ${P.more?`<p class="text-muted-foreground text-sm">${T.more}</p>`:''}`;}});
async function loadProblems(){
  try{const r=await fetch('/api/problems',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    const a=await r.json();S.problems={db:a.database.map(x=>({page:esc(x.page),title:esc(x.title),block:esc(x.block),ref:esc(x.ref),why:esc(UDI18n.why(x.why))})),src:a.source.map(x=>({source:esc(x.source),message:esc(UDI18n.why(x.message))})),more:!!a.more,
      /* Pages and folders that break the writing rules of their kind (T-20); kinds.js escapes the findings. */
      rules:(a.rules||[]).map(x=>({page:esc(x.page),title:esc(x.title),kind:x.kind,findings:x.findings||[]}))};}
  catch(e){S.problems={db:[],src:[],rules:[],more:false};toast(TX.msg.problemsUnread);return;}
  render();
}
async function loadTrash(){
  try{const r=await fetch('/api/trash',{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));
    S.trash=(await r.json()).map(x=>({id:esc(x.id),n:esc(x.n),t:x.t,place:esc(x.place),placeGone:!!x.placeDeleted,at:when(x.at),who:esc(x.who),purge:!!x.purge}));}
  catch(e){S.trash=[];toast(TX.msg.trashUnread);return;}
  render();
}
async function restoreTrash(sid){
  const x=(S.trash||[]).find(y=>y.id===sid);
  try{const r=await fetch('/api/trash/'+encodeURIComponent(sid)+'/restore',{...same,method:'POST'});
    if(r.status===400){toast(x&&x.placeGone?TX.msg.restoreFirst(plain(x.place.split(' › ').pop())):TX.msg.cannotGoBack);return;}
    if(!r.ok)throw new Error(String(r.status));
    const a=await r.json(),id=addNode(a.node),p=a.parent?SID[a.parent]:'';
    if(a.parent&&!(D[p]&&!D[p].gone)){toast(TX.msg.restoredReload);loadTrash();return;}
    if(p){D[p].kids.push(id);S.tog[p]=true;}else C.splice(C.filter(c=>D[c.id]&&D[c.id].real).length,0,asTop({id,i:D[id].i}));
    rebuildPlaces();const top=COLL[id]?COLL[id].id:id;if(C.some(c=>c.id===top))S.open[top]=true;S.just=id;
    toast(x&&x.placeGone?TX.msg.backPrivate(plain(D[id].n)):TX.msg.back(plain(D[id].n)));loadTrash();}
  catch(e){toast(e.message==='403'?TX.msg.mayNotAddThere:TX.msg.notRestored);}
}
/* Deleting for good asks for the name typed in, which the server checks (B-3): the trash's own name to empty it. A
   wrong name keeps the field open. */
function trashConfirm(key){const n=document.querySelector(`[data-trconfirm="${key}"]`);return n?n.value:'';}
async function trashGone(url,key,done){
  const confirm=trashConfirm(key);
  try{const r=await fetch(url,{...same,method:'DELETE',body:JSON.stringify({confirm})});
    if(r.status===400){S.trashAsk=key;render();const n=document.querySelector(`[data-trconfirm="${key}"]`);if(n){n.value=confirm;n.focus();}toast(key==='all'?TX.msg.typeTrash:TX.msg.typeName);return;}
    if(r.status===403){toast(TX.msg.onlyOwnerForever);return;}
    /* The instance asks the gate to have it confirmed (T-33): the gate's page, and back here to delete it. */
    if(r.status===202){const a=await r.json();if(a&&typeof a.approveUrl==='string'&&/^https?:\/\//.test(a.approveUrl)){toast(TX.msg.confirmGate(a.matchCode||''));location.assign(a.approveUrl);return;}}
    if(!r.ok)throw new Error(String(r.status));toast(done);}
  catch(e){toast(key==='all'?TX.msg.trashNotEmptied:TX.msg.notDeleted);}
  loadTrash();
}
function emptyTrash(){return trashGone('/api/trash','all',TX.trash.emptied);}
function purgeTrash(sid){return trashGone('/api/trash/'+encodeURIComponent(sid),sid,TX.trash.purged);}
/* Sorting the children by name keeps lines and spaces where they are: each group between them is sorted on its own. */
function sortKids(id,dir){
  const L=D[id].kids,old=L.slice(),groups=[[]];
  L.forEach(x=>{if(isDeco(x))groups.push([x],[]);else groups[groups.length-1].push(x);});
  const by=(a,b)=>dir*plain(D[a].n).localeCompare(plain(D[b].n),undefined,{numeric:true,sensitivity:'base'});
  const out=groups.flatMap(g=>g.length===1&&isDeco(g[0])?g:g.slice().sort(by));
  L.length=0;L.push(...out);rebuildPlaces();render();
  if(D[id].db)moveAll(out.map((x,i)=>[x,id,i?out[i-1]:'',D[id].sid]),()=>{L.length=0;L.push(...old);rebuildPlaces();render();});
}
/* Several entries move one after the other, each after the one before, so the server keeps their order. Whatever places
   entries waits for what was placed before it: a second sort, a line or a drop while the moves of the first are still on
   their way would otherwise mix with them, and the server would keep another order than the one shown (2026-11-24). */
let placing=Promise.resolve();
function inOrder(job){const run=placing.then(job);placing=run.catch(()=>{});return run;}
function moveAll(moves,undo){return inOrder(async()=>{for(const [id,cont,after,from] of moves)if(!await moveObject(id,cont,after,undo,from))return;});}
/* The order of nav2 with its lines, spaces and shown collections, as the account keeps it. A collection it does not know
   yet keeps its place. */
const n2Of=()=>C.filter(c=>!c.arch).map(c=>isDeco(c.id)?{k:D[c.id].t,id:c.id}:c.alias?{k:'show',id:c.id}:c.id);
function applyN2(list){
  if(!Array.isArray(list))return;const byId={};C.forEach(c=>{byId[c.id]=c;});const out=[];
  list.forEach(x=>{if(x&&typeof x==='object'){if((x.k==='line'||x.k==='space')&&/^d[0-9a-z]{4,20}$/.test(x.id)&&!D[x.id])out.push(asTop({id:decoDoc(x.id,x.k),i:'grid'}));
      else if(x.k==='show'&&typeof x.id==='string'&&D[x.id]&&D[x.id].t==='coll'&&!byId[x.id]&&!out.some(c=>c.id===x.id))out.push(asAlias(x.id));}
    else if(typeof x==='string'&&byId[x]){out.push(byId[x]);delete byId[x];}});
  C.forEach((c,i)=>{if(byId[c.id])out.splice(Math.min(i,out.length),0,c);});
  C.length=0;out.forEach(c=>C.push(c));
}

/* The settings of the workspace: widths, the order of nav2, what is kept open, zoom and theme. */
/* into is where New lands, Quick notes or a collection: the last choice stays (ADR-16, M-8). */
const KEEP=['s1','s2','w3','pin','limit','scale','theme','openEdit','into'];
/* With the database the account keeps them, so they follow it from browser to browser (M-28); a change goes to the
   server a moment later, once, and the browser keeps a copy for the next start and for the workspace without database. */
let sentSettings=null,settingsTimer=0;
function saveSettings(){
  const o={n2:n2Of()};KEEP.forEach(k=>{o[k]=S[k];});const j=JSON.stringify(o);
  try{localStorage.setItem('ud.workspace',j);}catch(e){}
  if(!S.canCreate||j===sentSettings)return;
  clearTimeout(settingsTimer);settingsTimer=setTimeout(()=>{sentSettings=j;fetch('/api/settings',{...same,method:'PUT',body:j}).then(r=>{if(!r.ok)sentSettings=null;}).catch(()=>{sentSettings=null;});},600);
}
/* The account's settings come first; the browser's copy only where the account has none yet. */
function loadSettings(server){
  let o=null;
  if(server&&typeof server==='object'&&!Array.isArray(server)&&Object.keys(server).length)o=server;
  else try{o=JSON.parse(localStorage.getItem('ud.workspace')||'null');}catch(e){o=null;}
  if(!o||typeof o!=='object')return null;
  KEEP.forEach(k=>{if(o[k]!==undefined&&k!=='pin')S[k]=o[k];});return o;
}
/* ---- The view Files (ADR-28): roots, folders and files of the content store ----
   nav2 lists the roots: the folder of the tenant, the user's own folder and collections. nav3 shows one folder at a
   time with its path, and takes uploads by its button or by dropping files on it; a file opens in the window with its
   preview, its versions and a download. Without the store on the server, the view keeps the made-up content. */
/* busy counts the requests of the view under way: each draws the view again when its answer comes. */
const FS={on:false,pending:false,roots:[],dirs:{},cur:{},ups:[],chunk:8<<20,admin:false,form:null,busy:0};
const fbusy=async work=>{FS.busy++;try{return await work();}finally{FS.busy--;}};
TYPE.file=['page',TX.types.file];TYPE.fdir=['folder',TX.types.fdir];
const fsize=n=>n<1024?n+' B':n<1<<20?Math.round(n/1024)+' KB':n<1<<30?(n/1048576).toFixed(1)+' MB':(n/1073741824).toFixed(1)+' GB';
const fget=async url=>{const r=await fetch(url,{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)throw new Error(String(r.status));return r.json();};
const fsend=async(url,method,body)=>{const r=await fetch(url,{...same,method,body:body===undefined?undefined:JSON.stringify(body)});
  const a=r.status===204?{}:await r.json().catch(()=>({}));if(!r.ok)throw new Error(UDI18n.said(a.error)||String(r.status));return a;};
const loadRoots=()=>fbusy(async()=>{
  let a;try{const r=await fetch('/api/files'+(S.showArch?'?archive=1':''),{credentials:'same-origin',headers:{Accept:'application/json'}});if(!r.ok)return;a=await r.json();}catch(e){return;}
  FS.on=true;FS.roots=a.roots;FS.admin=a.admin;FS.chunk=a.chunk||FS.chunk;FS.text=a.text||{};
  if(!FS.roots.some(x=>x.id===S.sec.files)&&!['ext','newfcoll'].includes(S.sec.files))S.sec.files=(FS.roots.find(x=>x.role==='user')||FS.roots[0]||{id:'ext'}).id;
  render();
});
const loadDir=id=>fbusy(async()=>{
  FS.dirs[id]=FS.dirs[id]||{loading:true,entries:[]};
  try{const a=await fget('/api/files/'+encodeURIComponent(id)+'/list');FS.dirs[id]={...a,loading:false};}
  catch(e){FS.dirs[id]={failed:true,entries:[]};}
  drawDir(id);render();
});
/* A folder opens in the window as a table of what lies in it (T-221): size, date and who, above it the way to it in the
   view Files. The entries come with the list of the folder, and every load draws the table again. */
const dirKey=id=>'folder:'+id;
function showDir(id){
  const key=dirKey(id);
  if(!D[key])pseudo(key,{t:'fdir',n:'…',path:'',place:TX.fv.files,vis:'',stat:'',folder:id,html:`<p class="text-muted-foreground text-sm">${TX.fv.folderLoading}</p>`});
  D[key].root=S.sec.files;drawDir(id);openDoc(key);
}
function drawDir(id){
  const doc=D[dirKey(id)],d=FS.dirs[id];if(!doc||!d||d.loading)return;
  const F_=TX.fv;
  if(d.failed){doc.html=`<p class="text-muted-foreground text-sm">${F_.folderFailed}</p>`;return;}
  const path=[d.place,d.n].filter(Boolean).join(' › '),name=esc(d.n),tags=e=>(e.tags||[]).map(x=>'#'+esc(x)).join(' ');
  /* Who changed and the tags give way on a narrow screen. */
  const rows=d.entries.map(e=>{const file=e.t==='file';
    return `<tr data-frow="${e.id}"><td><button type="button" class="btn" data-variant="link" data-size="sm" data-act="${file?'fopen':'fdir'}" data-id="${e.id}"${file?'':` data-show="1" data-root="${doc.root}"`} data-keep="fv:${e.id}">${icon(file?'page':'folder')}<span>${esc(e.n)}</span></button></td><td>${file?fsize(e.size):'–'}</td><td>${when(e.ch)}</td><td class="hidden sm:table-cell">${esc(e.by||'')}</td><td class="hidden sm:table-cell">${tags(e)}</td></tr>`;}).join('');
  Object.assign(doc,{n:name,path:esc(path),place:esc(d.place||F_.files),stat:F_.entries(d.entries.length),
    html:`<p class="text-muted-foreground text-sm" data-fplace>${F_.path(esc(path))}</p>`+(d.entries.length
      ?`<div class="table-container"><table class="table" aria-label="${F_.folderTable(name)}"><thead><tr><th>${F_.name}</th><th>${F_.size}</th><th>${F_.changed}</th><th class="hidden sm:table-cell">${F_.by}</th><th class="hidden sm:table-cell">${F_.tags}</th></tr></thead><tbody>${rows}</tbody></table></div>`
      :`<p class="text-muted-foreground text-sm">${F_.emptyFolder}</p>`)});
}
const froot=()=>FS.roots.find(x=>x.id===S.sec.files);
/* The path from the root to the folder shown: each step was opened from the one before, so all of them are known. */
function fcrumbs(root,cur){const out=[];for(let x=cur;x;x=FS.dirs[x]&&FS.dirs[x].parent){out.unshift(x);if(x===root)break;}
  /* The last step is the folder shown: its name only opens its table. */
  return out.map((x,k)=>`<a href="#" ${k===out.length-1?'data-act="fshow" aria-current="location"':'data-act="fdir" data-show="1"'} data-id="${x}">${esc(FS.dirs[x]&&FS.dirs[x].n||'')}</a>`).join(' › ');}
function filesNav3(){
  const sec=S.sec.files;
  /* A small form of a panel: C22's small field and outline button side by side. */
  const pform=(attrs,keep,value,label)=>`<form class="flex gap-1.5" ${attrs}><input class="input" data-size="sm" name="title" value="${value}" data-keep="${keep}" aria-label="${label}" required maxlength="200"><button type="submit" class="btn" data-variant="outline" data-size="sm">${TX.fv.make}</button></form>`;
  const F_=TX.fv,loading=`<p class="text-muted-foreground text-xs">${TX.trash.loading}</p>`;
  if(sec==='newfcoll')return `<div>${panel(`${ptitle(F_.newColl)}${pform('data-fform="coll"','fcoll',F_.files,F_.collName)}${hint(F_.collHint)}`)}</div>`;
  const r=froot();if(!r)return loading;
  const cur=FS.cur[r.id]||r.id,d=FS.dirs[cur];
  if(!d){loadDir(cur);return loading;}
  const room=r.limit>0?F_.roomOf(fsize(r.used),fsize(r.limit)):F_.used(fsize(r.used));
  const rows=d.entries.map(e=>{const t=at(S.focus),key=SID[e.id],sel=t&&key&&t.d===key;
    return e.t==='file'?`<li><div data-frow="${e.id}"><span data-toggle aria-hidden="true"></span><button type="button" data-act="fopen" data-id="${e.id}" title="${esc(e.n)}"${sel?' aria-current="page"':''}>${icon('page')}<span>${esc(e.n)}</span></button><small title="${F_.versions(e.versions)}">${fsize(e.size)}</small></div></li>`
      :`<li><div data-frow="${e.id}"><button type="button" data-toggle data-act="fdir" data-id="${e.id}" aria-expanded="false" aria-label="${F_.open(esc(e.n))}">${icon('chev')}</button><button type="button" data-act="fdir" data-id="${e.id}" data-show="1" title="${esc(e.n)}">${icon('folder')}<span>${esc(e.n)}</span></button></div></li>`;}).join('');
  /* An upload under way: its name, C22's progress bar, its state. */
  const ups=FS.ups.filter(u=>u.dir===cur).map(u=>`<div class="flex flex-col gap-1" data-fup="${esc(u.name)}"><span class="text-xs">${esc(u.name)}</span><progress class="progress" max="${u.size||1}" value="${u.done}" aria-label="${esc(u.name)}"></progress><span class="text-muted-foreground text-xs">${u.err?esc(u.err):u.state}</span></div>`).join('');
  const tools=d.canEdit?`<div class="flex flex-wrap gap-1.5">${pbtn(`data-act="fup" data-id="${cur}"`,F_.upload,'plus')}${pbtn(`data-act="fnewdir" data-id="${cur}"`,F_.newFolder,'folder')}</div>
    <input type="file" multiple hidden data-fpick="${cur}" aria-label="${F_.toUpload}">`:hint(r.role==='tenant'?F_.everyone:F_.readOnly);
  const form=FS.form===cur?pform(`data-fform="dir" data-id="${cur}"`,`fdir:${cur}`,F_.newFolder,F_.folderName):'';
  /* The archive (T-34): the note that it is read only, and archiving or restoring for its owner and administrators. */
  const arch=(r.archived?`<p class="text-sm" role="status" data-archived-note><span class="badge" data-variant="secondary">${icon('box')} ${TA.archived}</span> ${TA.note}</p>`:'')
    +(r.archive&&cur===r.id?`<div>${pbtn(`data-act="${r.archived?'funarchive':'farchive'}" data-id="${r.id}"`,r.archived?TA.restore:TA.archive,'box')}</div>`:'');
  return `<div id="tree" class="flex flex-col gap-2" data-fdrop="${d.canEdit?cur:''}">${colLabel(esc(r.n))}${hint(`${fcrumbs(r.id,cur)} · ${room}`,' data-fpath')}${arch}${tools}${form}
    <ul class="workspace-tree">${rows||(d.loading?'':`<li class="text-muted-foreground">${F_.emptyFolder}</li>`)}</ul>${ups}</div>`;
}
/* A file opens in the window like any document: what the browser may show inline is shown, everything else is a
   download; the versions list who changed it and when, and an older one comes back as a new version. */
const openFile=sid=>fbusy(()=>showFile(sid));
async function showFile(sid){
  const key=keyOf(sid);
  const F_=TX.fv;
  if(!D[key])pseudo(key,{t:'file',n:'…',path:F_.store,vis:'',stat:'',html:`<p class="text-muted-foreground text-sm">${TX.trash.loading}</p>`});
  D[key].sid=sid;openDoc(key);render();
  let f;try{f=await fget('/api/files/'+encodeURIComponent(sid));}catch(e){D[key].html=`<p class="text-muted-foreground text-sm">${F_.failed}</p>`;render();return;}
  const url=f.content,dl=url+'?download=1';
  /* The preview sits in C22's frame (figure.card): never wider than the window. A spreadsheet shows as tables (sheets.js,
     ADR-31), its PDF preview one click away. */
  const fig=(inner,attrs='')=>`<figure class="card items-center p-1"${attrs}>${inner}</figure>`;
  const pdf=f.preview==='pdf'?fig(`<p class="text-muted-foreground text-sm">${F_.loadingPreview}</p>`,` data-pdf="${f.pdf}"`):'';
  const preview=f.sheets?`<div data-sheets="${sid}"></div>${pdf?`<details><summary>${F_.pdfPreview}</summary>${pdf}</details>`:''}`
    :f.preview==='image'?fig(`<a href="${url}" target="_blank" rel="noopener"><img class="max-w-full" src="${f.thumb}" alt="${esc(f.n)}"></a>`)
    :pdf||(f.preview==='video'?fig(`<video class="max-w-full" src="${url}" controls preload="metadata"></video>`):`<div class="alert"><section>${F_.noPreview(esc(f.type))}</section></div>`);
  if(f.sheets&&window.UDSheets)UDSheets.forget(sid);
  if(window.UDFileNotes)UDFileNotes.forget(sid);
  // A version an agent uploaded with the content of a file it read, to where more may read it, is marked until a person
  // checks it (T-40, as the changes of agents after reading what fewer may read, T-38).
  const vrows=f.history.map((v,k)=>[`${v.n}`,when(v.at),esc(v.who)+(v.wider?` <span class="badge" data-variant="outline" data-file-wider>${F_.wider}</span>`:''),fsize(v.size),`<a class="btn" data-variant="link" data-size="sm" href="${url}?v=${v.n}&amp;download=1">${F_.download}</a>`+(k&&(f.canEdit||f.canReview)?`<button type="button" class="btn" data-variant="link" data-size="sm" data-act="frestore" data-id="${sid}" data-n="${v.n}">${F_.restore}</button>`:'')+(v.wider&&(f.canEdit||f.canReview)?`<button type="button" class="btn" data-variant="link" data-size="sm" data-act="fcheck" data-id="${sid}" data-n="${v.n}">${F_.checked}</button>`:'')]);
  Object.assign(D[key],{usedIn:(f.usedIn||[]).map(esc),n:esc(f.n),path:esc(f.place)+' › '+esc(f.n),place:esc(f.place),by:esc(f.by||f.owner),ch:when(f.ch),created:when(f.created,false),vis:F_.asFolder,share:f.share||null,tags:(f.tags||[]).map(esc),canEdit:!!f.canEdit,stat:F_.stat(fsize(f.size),f.versions),fparent:f.parent,
    html:`${preview}${f.share&&(f.share.open_by||[]).length?note(F_.samba(esc(f.share.open_by.join(', '))),' data-open-note'):''}<div class="flex flex-wrap gap-1.5" data-file-actions><a class="btn" data-variant="outline" data-size="xs" href="${dl}">${icon('down')}${F_.download}</a>${f.canEdit?`${pbtn(`data-act="fup" data-file="${sid}"`,F_.uploadNew,'plus')}${pbtn(`data-act="ftrash" data-id="${sid}"`,F_.toTrash,'trash')}<input type="file" hidden data-fpick-file="${sid}" aria-label="${F_.newVersion}">`:''}</div>
      ${window.UDFileNotes?`<section data-file-notes="${sid}"></section>`:''}
      <h2>${F_.versionsTitle}</h2>${f.canEdit||f.canReview?tableHtml([F_.version,F_.when,F_.who,F_.size,''],vrows):`<p class="text-muted-foreground text-sm">${F_.forEditors}</p>`}
      <h2>${F_.usedIn}</h2>${(f.usedIn||[]).length?`<ul class="text-sm" data-file-used>${f.usedIn.map(x=>`<li>${esc(x)}</li>`).join('')}</ul>`:`<p class="text-muted-foreground text-sm" data-file-used>${F_.unused}</p>`}`});
  render();
}
/* PDF, and Office files through the optional Office module, show in pdf.js, served by UnderDoc itself
   (assets/app/pdfjs). The pages are drawn once; each redraw of the window takes the same canvases again. */
const PDFS={};
/* A hit of the search in a PDF (#page=3) opens it at that page (T-37): the page wanted per preview, drawn at least up
   to it, and scrolled to once it is there. */
const PDF_AT={};
function pdfGoto(sid,n){const url='/api/files/'+encodeURIComponent(sid)+'/pdf',p=PDFS[url];PDF_AT[url]=n;
  if(p&&p.state==='done'&&n>p.shown&&n<=p.pages){delete PDFS[url];document.querySelectorAll('[data-pdf]').forEach(el=>{if(el.dataset.pdf===url)el.replaceChildren();});}
  mountPDFs();}
window.UDPdfGoto=pdfGoto;
function pdfScroll(el,url){const n=PDF_AT[url],c=n&&el.querySelector(`canvas[data-page="${n}"]`);if(!c)return;delete PDF_AT[url];requestAnimationFrame(()=>c.scrollIntoView({block:'start'}));}
function mountPDFs(){
  document.querySelectorAll('[data-pdf]').forEach(el=>{const url=el.dataset.pdf,p=PDFS[url];
    if(!p){PDFS[url]={state:'loading',nodes:[]};const box=document.createElement('div');
      const v=(document.querySelector('script[src*="/assets/app/demo.js"]')?.src.split('?v=')[1])||'';
      import('/assets/app/pdfjs/viewer.mjs?v='+v).then(m=>m.show(box,url,{maxPages:Math.max(30,PDF_AT[url]||0)})).then(r=>{PDFS[url]={state:'done',nodes:[...box.children],pages:r.pages,shown:r.shown};render();})
        .catch(e=>{PDFS[url]={state:'failed',nodes:[],error:String(e)};render();});return;}
    if(p.state==='done'&&!el.querySelector('canvas')){el.replaceChildren(...p.nodes);if(p.pages>p.shown){const n=document.createElement('p');n.className='text-muted-foreground text-sm';n.textContent=TX.fv.pdfShown(p.shown,p.pages);el.append(n);}}
    else if(p.state==='failed'&&!el.dataset.failed){el.dataset.failed='1';el.innerHTML=`<div class="alert"><section>${TX.fv.pdfFailed}</section></div>`;}
    if(p.state==='done')pdfScroll(el,url);});
}
new MutationObserver(()=>{if(document.querySelector('[data-pdf]'))mountPDFs();}).observe(document.documentElement,{childList:true,subtree:true});
/* Attachments of a page: images pasted into it (ADR-28). They belong to the page; "Move to the files" makes one a file
   in the files of the space, or the user's own, and the page shows the file from then on. */
async function uploadAttachment(key,f){
  const up={name:f.name,size:f.size,done:0,state:TX.fv.uploading,dir:null};
  const done=await uploadOne(f,{page:D[key].sid},up);loadAttachments(key);return {url:done.url,name:f.name};
}
async function loadAttachments(key){
  try{const r=await fetch('/api/pages/'+encodeURIComponent(D[key].sid)+'/attachments',{credentials:'same-origin',headers:{Accept:'application/json'}});
    if(!r.ok)return;D[key].atts=await r.json();render();}catch(e){}
}
function attachmentsHtml(d){
  if(!d.atts||!d.atts.length)return '';const key=Object.keys(D).find(k=>D[k]===d);
  return `<h3>${TX.fv.attachments}</h3>${factList(d.atts.map(a=>[fsize(a.size),`<a href="${a.url}" target="_blank" rel="noopener">${esc(a.name)}</a>${a.wider?` <span class="badge" data-variant="outline" data-att-wider>${TX.fv.wider}</span>`:''}${d.canEdit?` <button type="button" class="btn" data-variant="link" data-size="sm" data-act="fatt" data-id="${key}" data-att="${a.id}" data-keep="fatt:${key}:${a.id}">${TX.fv.toFiles}</button>`:''}${a.wider&&d.canEdit?` <button type="button" class="btn" data-variant="link" data-size="sm" data-act="acheck" data-id="${key}" data-att="${a.id}" data-keep="acheck:${key}:${a.id}">${TX.fv.checked}</button>`:''}`]))}`;
}
async function moveAttachment(key,att){
  const sid=D[key].sid,top=COLL[key]&&D[COLL[key].id].sid;
  try{let parent=null;
    if(top){const l=await fget('/api/spaces/'+encodeURIComponent(top)+'/files');if(l.root)parent=l.root.id;}
    if(!parent){const a=await fget('/api/files');parent=(a.roots.find(r=>r.role==='user')||{}).id;}
    const f=await fsend('/api/pages/'+encodeURIComponent(sid)+'/attachments/'+encodeURIComponent(att)+'/move','POST',{parent});
    toast(TX.msg.movedToFiles(f.n));reloadDoc(key);}
  catch(e){toast(e.message);}
}
/* Uploads go in chunks, and a broken one resumes where the server says it stands: the browser keeps the ID of each
   upload under its target, name, size and date, so choosing the same file again continues it. */
const upKey=(target,f)=>'ud-upload:'+JSON.stringify([target.parent||target.file||target.page,f.name,f.size,f.lastModified]);
const keep={get:k=>{try{return localStorage.getItem(k);}catch(e){return null;}},set:(k,v)=>{try{localStorage.setItem(k,v);}catch(e){}},del:k=>{try{localStorage.removeItem(k);}catch(e){}}};
const pause=ms=>new Promise(r=>setTimeout(r,ms));
async function uploadOne(f,target,up){
  const k=upKey(target,f);let u=null;
  const kept=keep.get(k);if(kept){try{u=await fget('/api/uploads/'+encodeURIComponent(kept));}catch(e){keep.del(k);}}
  if(!u){u=await fsend('/api/uploads','POST',{...target,name:f.name,size:f.size});keep.set(k,u.id);}
  let off=u.received,tries=0;up.done=off;
  while(off<f.size){
    const end=Math.min(off+(u.chunk||FS.chunk),f.size);let r=null;
    try{r=await fetch('/api/uploads/'+encodeURIComponent(u.id),{method:'PATCH',credentials:'same-origin',headers:{'Upload-Offset':String(off),Accept:'application/json'},body:f.slice(off,end)});}catch(e){r=null;}
    if(r&&(r.ok||r.status===409)){const a=await r.json();off=a.received;up.done=off;tries=0;render();continue;}
    if(r&&r.status!==408&&r.status<500){const a=await r.json().catch(()=>({}));keep.del(k);throw new Error(UDI18n.said(a.error)||String(r.status));}
    /* A break of the network or a server that fails for a moment: a few tries, each waiting longer, then the upload
       waits for the same file to be chosen again. */
    if(++tries>5)throw new Error(TX.fv.broke);
    up.state=TX.fv.waiting(tries);render();await pause(500*2**tries);
  }
  up.state=TX.fv.finishing;render();
  const done=await fsend('/api/uploads/'+encodeURIComponent(u.id)+'/finish','POST');keep.del(k);return done;
}
/* The way of the browser (ADR-24): the uploader's browser reads the text of a PDF with pdf.js and gives it to the search,
   its pages apart by a form feed as on the server (ADR-34);
   the server reads it as well where its way is on, and the search knows which text came from where. */
async function browserText(id){
  try{const v=(document.querySelector('script[src*="/assets/app/demo.js"]')?.src.split('?v=')[1])||'';
    const m=await import('/assets/app/pdfjs/viewer.mjs?v='+v),pages=await m.text('/api/files/'+encodeURIComponent(id)+'/pdf');
    const text=pages.join('\f');if(text.trim())await fsend('/api/files/'+encodeURIComponent(id)+'/text','PUT',{text:text.slice(0,250000)});}
  catch(e){/* the server reads it too, where its way is on */}
}
/* The text of an image, read with Tesseract.js (deu+eng) in the same browser; its worker is the one script whose policy
   allows WebAssembly. A browser without WebAssembly SIMD leaves the text to the server. */
const OCR_TYPES=['image/png','image/jpeg','image/webp','image/bmp'];
async function browserOCR(id){
  try{const v=(document.querySelector('script[src*="/assets/app/demo.js"]')?.src.split('?v=')[1])||'';
    const m=await import('/assets/app/tesseract/ocr.mjs?v='+v),text=(await m.text('/api/files/'+encodeURIComponent(id)+'/content')).trim();
    if(text)await fsend('/api/files/'+encodeURIComponent(id)+'/text','PUT',{text:text.slice(0,250000)});}
  catch(e){/* the server reads it too, where its way is on */}
}
async function uploadFiles(files,target,dir){
  for(const f of files){
    const up={name:f.name,size:f.size,done:0,state:TX.fv.uploading,dir};FS.ups.push(up);render();
    try{const done=await uploadOne(f,target,up);up.state='done';up.result=done;
      /* In a reviewed place the upload of an agent waits as a proposal (T-124): no file yet, the answer says so. */
      if(done.proposed)toast(done.message||TX.msg.proposed);
      if(done.id&&FS.text.browser){if(done.type==='application/pdf')browserText(done.id);else if(OCR_TYPES.includes(done.type))browserOCR(done.id);}}catch(e){up.err=e.message;}
    render();
  }
  setTimeout(()=>{FS.ups=FS.ups.filter(u=>u.err);render();},2500);
  /* A new version shows in the window at once: the file loads beside its folder, not after it (T-162). */
  await Promise.all([dir?loadDir(dir):null,target.file?openFile(target.file):null]);
  await loadRoots();
}
function filesAct(act,a){
  switch(act){
    /* The arrow only moves the list; the name also opens the table of the folder, from the list or from another table. */
    case 'fdir':if(a.root)S.sec.files=a.root;FS.cur[S.sec.files]=a.id;FS.form=null;if(a.show)showDir(a.id);if(!FS.dirs[a.id]||!FS.dirs[a.id].loading)loadDir(a.id);break;
    case 'fopen':openFile(a.id);break;
    case 'fshow':showDir(a.id);loadDir(a.id);break;
    case 'fnewdir':FS.form=FS.form===a.id?null:a.id;break;
    case 'fup':{const pick=a.file?document.querySelector(`[data-fpick-file="${a.file}"]`):document.querySelector(`[data-fpick="${a.id}"]`);if(pick)pick.click();return false;}
    case 'frestore':fsend('/api/files/'+encodeURIComponent(a.id)+'/versions/'+encodeURIComponent(a.n)+'/restore','POST').then(()=>{toast(TX.msg.restoredVersion);openFile(a.id);const p=D[SID[a.id]]&&D[SID[a.id]].fparent;if(p)loadDir(p);}).catch(e=>toast(e.message));break;
    case 'fcheck':fsend('/api/files/'+encodeURIComponent(a.id)+'/versions/'+encodeURIComponent(a.n)+'/check','POST').then(()=>{toast(TX.msg.checked);openFile(a.id);}).catch(e=>toast(e.message));break;
    case 'ftrash':{const key=SID[a.id],parent=D[key]&&D[key].fparent;fsend('/api/objects/'+encodeURIComponent(a.id),'DELETE').then(()=>{toast(TX.msg.toTrash);const w=S.wins[S.focus];if(w.tabs[0].d===key)fallback(w);if(parent)loadDir(parent);loadRoots();}).catch(e=>toast(e.message));break;}
  }
  return true;
}
document.addEventListener('change',e=>{const n=e.target;if(!n.files||!n.files.length)return;
  if(n.dataset.fpick!==undefined){uploadFiles([...n.files],{parent:n.dataset.fpick},n.dataset.fpick);n.value='';}
  else if(n.dataset.fpickFile!==undefined){uploadFiles([...n.files],{file:n.dataset.fpickFile},D[SID[n.dataset.fpickFile]]&&D[SID[n.dataset.fpickFile]].fparent);n.value='';}});
document.addEventListener('submit',e=>{const f=e.target.closest('[data-fform]');if(!f)return;e.preventDefault();const title=f.elements.title.value.trim();if(!title)return;
  if(f.dataset.fform==='dir'){const parent=f.dataset.id;fsend('/api/folders','POST',{title,parent}).then(()=>{FS.form=null;loadDir(parent);}).catch(e=>toast(e.message));}
  else if(window.UDRights)UDRights.create({title,url:'/api/files/collections',onMade:a=>{S.sec.files=a.id;loadRoots();}});
  else fsend('/api/files/collections','POST',{title}).then(a=>{S.sec.files=a.id;loadRoots();}).catch(e=>toast(e.message));});
/* Files dropped from the desktop onto the folder shown in nav3 are uploaded into it. */
document.addEventListener('dragover',e=>{const z=e.target.closest&&e.target.closest('[data-fdrop]');if(z&&z.dataset.fdrop&&e.dataTransfer&&[...e.dataTransfer.types].includes('Files')){e.preventDefault();e.dataTransfer.dropEffect='copy';}});
document.addEventListener('drop',e=>{const z=e.target.closest&&e.target.closest('[data-fdrop]');if(!z||!z.dataset.fdrop||!e.dataTransfer||!e.dataTransfer.files.length)return;e.preventDefault();
  uploadFiles([...e.dataTransfer.files],{parent:z.dataset.fdrop},z.dataset.fdrop);});

const isMockup=()=>document.getElementById('root').hasAttribute('data-demo');
/* C22's .empty in place of the workspace. Loading the page anew also takes the way to the sign-in where that is what is
   missing. */
function noState(){
  const root=document.getElementById('root');
  root.innerHTML=`<div class="empty" role="alert"><header><h2>${TX.msg.noState}</h2><p>${TX.msg.noStateHint}</p></header><section><button type="button" class="btn">${TX.msg.reload}</button></section></div>`;
  root.querySelector('button').onclick=()=>location.reload();
}
async function boot(){
  let fileStart=null;
  if(window.C22AppWorkspaceDrag)C22AppWorkspaceDrag.attach(DRAG);
  if(window.UnderDocBlockDrag)UnderDocBlockDrag.attach(BDRAG);
  let st=null;
  /* /dev/ui shows only the made-up content of the mockup: every component in use, nothing from the server. Which of the
     two this page is, the server wrote into it (B-66): the app without its state says so and never shows the mockup. */
  if(!isMockup()){
    try{const r=await fetch('/api/state',{credentials:'same-origin',headers:{Accept:'application/json'}});if(r.ok)st=await r.json();}catch(e){}
    if(!st){noState();return;}
  }
  if(st){
    S.user=st.user;S.modules=st.modules||[];S.real=true;
    /* The switches of the mockup follow the server's modules (B-61). The AI drawer answers from the mockup only (M-13): a
       module AI that is on answers in the search (modassets/ai), so the drawer and its buttons stay away. */
    S.modules.forEach(m=>{if(m.id in S.mods)S.mods[m.id]=m.on&&!m.hidden;});S.mods.ai=false;
    /* The register of modules (ADR-38): what the server lists as on, with the helpers of the shell. */
    if(window.UDModules){UDModules.setup(S.modules,{esc,icon,render,open:openByID,addNode,api:(url,opt)=>fetch(url,{...same,...(opt||{})})});UDModules.kinds().forEach(k=>{TYPE[k.id]=[k.icon,esc(k.name)];});}if(window.UDRights)UDRights.setup(render,S.user);S.timeOn=S.modules.some(m=>m.id==='time'&&m.on&&!m.hidden);if(S.timeOn)timePseudos();S.canCreate=st.canCreate;S.canSpaces=!!st.canSpaces;S.files=!!st.files;S.pdf=!!st.pdf;loadTemplates();if(st.canCreate)loadResources();
    /* The made-up collections of the mockup stay out of the real app (T-106). */
    C.length=0;S.favs=st.favorites;S.recents=st.recents;S.open={};S.pin={};
    const tops=st.collections.map(addNode);
    tops.slice().reverse().forEach(id=>{C.unshift(asTop({id,i:D[id].i}));});
    if(!st.user.admin){PROFADM.length=0;}
    if(st.files){FS.pending=true;loadRoots().finally(()=>{FS.pending=false;render();});const m=location.pathname.match(/^\/o\/([0-9a-z]{10})$/);if(m&&!SID[m[1]])fileStart=m[1];}
    /* What a save over SMB could not bring in, said when the workspace opens; the profile lists it (ADR-30). */
    if((st.shareRefused||[]).length){const x=st.shareRefused[0],more=st.shareRefused.length-1;
      setTimeout(()=>{S.toast=TX.refused(x,more);render();setTimeout(()=>{S.toast='';render();},9000);},0);}
  }
  const kept=loadSettings(st&&st.settings);
  if(kept)applyN2(kept.n2);
  if(kept){Object.keys(kept.pin||{}).forEach(k=>{if(D[k]){S.pin[k]=kept.pin[k];if(kept.pin[k])S.open[k]=true;}});}
  if(window.udTheme)S.theme=window.udTheme();
  rebuildPlaces();
  if(S.into!=='qn'&&!C.some(c=>c.id===S.into&&!isDeco(c.id)))S.into='qn';
  const own=S.real?await resolveAddress():new Map();
  let start=idFromPath();
  if(start&&D[start]&&own.has(D[start].sid)){const o=own.get(D[start].sid);S.view=o.view;S.sec[o.view]=o.sec;}
  /* An address inside an archived space (T-34): the archive loads, so the space opens read only. */
  if(!start&&S.real&&/^\/o\/[0-9a-z]{10}$/.test(location.pathname)){await loadArchive(true);start=idFromPath();if(start)fileStart=null;}
  const first=C.find(c=>D[c.id].real&&!c.arch);
  if(start&&D[start]){openDoc(start);const top=COLL[start]?COLL[start].id:start;if(C.some(c=>c.id===top))S.open[top]=true;}
  else if(first){S.open[first.id]=true;const home=D[first.id].kids.find(k=>D[k].t==='page');S.wins=[{tabs:[newTab(home||first.id,true)],a:0,hist:[home||first.id]}];if(home)loadDoc(home);}
  /* Without a collection the real app opens an empty window, never a page of the mockup (T-106). */
  else if(S.real)S.wins=[{tabs:[newTab(null,true)],a:0,hist:[]}];
  /* The windows of the address, with the document of the path in the active one. */
  const lay=S.real&&layoutFrom(location.search);
  if(lay){S.wins=lay.wins;S.focus=lay.focus;if(start&&D[start]&&at(S.focus).d!==start)openDoc(start);
    /* A tab behind another one is not opened yet: its page loads once it is turned to (B-57). */
    S.wins.forEach(w=>w.tabs.forEach(t=>{if(t.d&&D[t.d].real&&!D[t.d].loaded)D[t.d].stale=true;}));}
  fileStarting=!!fileStart;S.booted=true;render();
  /* A visit of an address is a viewing; a reload, or back to it from elsewhere, is not (T-220). */
  if((performance.getEntriesByType('navigation')[0]||{}).type==='navigate'){if(fileStart)noteSid(fileStart);else if(start&&idFromPath()===start)noteView(start);}
  if(!fileStart&&start&&location.hash)goAnchor(start,anchorOf(location.hash));
  /* An address of a file opens the view Files with the file in the window. */
  /* With an anchor <sheet>!<range>, as a hit of the search in a spreadsheet carries it, the table view opens there (ADR-31). */
  if(fileStart)fget('/api/files/'+fileStart).then(f=>{S.view='files';S.rail=true;const at=decodeURIComponent(location.hash.slice(1)),page=/^page=([1-9][0-9]{0,4})$/.exec(at);if(page)pdfGoto(f.id,+page[1]);else if(at&&window.UDSheets)UDSheets.goto(f.id,at);fileStarting=false;openFile(f.id);})
    .catch(()=>{fileStarting=false;syncLayout();});
}
/* A link inside a page to another page opens it in the window, as a click in the list does; Ctrl or the middle button
   leave it to the browser. */
document.addEventListener('click',e=>{const l=e.target.closest&&e.target.closest('article.typeset a[href^="/o/"]');if(!l||e.ctrlKey||e.metaKey||e.shiftKey||e.button!==0)return;
  const [path,...rest]=l.getAttribute('href').slice(3).split('#'),hash=rest.join('#');
  const id=SID[path.split('/').map(decodeURIComponent).join('/')];if(!id)return;e.preventDefault();e.stopPropagation();
  const before=location.pathname;openDoc(id);
  if(!hash){render();return;}
  /* The anchor belongs to the address: a step of its own within the document, else part of the step openDoc made. */
  if(addressed(id)){const a=addressOf(id),to=a+location.search+'#'+hash;
    if(before!==a)history.replaceState(history.state,'',to);else if(location.hash!=='#'+hash)history.pushState({id},'',to);}
  render();goAnchor(id,anchorOf(hash));},true);
/* A long press on a touch screen is the right click (ADR-17): a finger held still for half a second opens the same menu
   as the right mouse button, so what only the right click offers (Trash, Problems, Delete …) is in reach on a phone too.
   Where the browser opens a menu of its own on a long press, its event comes first and this one stays away, or it comes
   later and is dropped; the finger lifting after the menu opened clicks nothing (M-28, phone width). */
const PRESS={ms:500,slack:10,timer:0,at:null,done:false};
function longPress(){
  const stop=()=>{clearTimeout(PRESS.timer);PRESS.at=null;};
  document.addEventListener('pointerdown',e=>{PRESS.done=false;stop();if(e.pointerType!=='touch'||!e.isPrimary)return;PRESS.at={x:e.clientX,y:e.clientY,el:e.target};
    PRESS.timer=setTimeout(()=>{const p=PRESS.at;PRESS.at=null;if(!p||!p.el.isConnected)return;PRESS.done=true;
      p.el.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:p.x,clientY:p.y,button:2,buttons:2}));},PRESS.ms);},true);
  document.addEventListener('pointermove',e=>{if(e.pointerType==='touch'&&PRESS.at&&Math.hypot(e.clientX-PRESS.at.x,e.clientY-PRESS.at.y)>PRESS.slack)stop();},true);
  ['pointerup','pointercancel'].forEach(k=>document.addEventListener(k,e=>{if(e.pointerType==='touch')stop();},true));
  /* On the window, so it comes before the listeners of the document. */
  addEventListener('contextmenu',e=>{if(!e.isTrusted)return;if(PRESS.done){e.preventDefault();e.stopImmediatePropagation();return;}stop();},true);
  addEventListener('click',e=>{if(!PRESS.done)return;PRESS.done=false;e.preventDefault();e.stopImmediatePropagation();},true);
}
longPress();
/* Turned on its side a phone may be wider than 48rem: the form changes with the width, so the workspace is drawn anew. */
matchMedia('(width < 48rem)').addEventListener('change',()=>{if(S.booted)render();});
window.addEventListener('popstate',()=>{const id=idFromPath();if(id&&D[id]){if(phone())S.rail=false;const w=S.wins[S.focus];const k=w.tabs.findIndex(t=>t.d===id);if(!w.tabs[w.a]||w.tabs[w.a].d!==id)noteView(id);if(k<0){w.tabs[0]=newTab(id,true);w.a=0;}else w.a=k;if(D[id].real&&!D[id].loaded)loadDoc(id);render();}});
/* A change of the anchor alone (the address bar, back and forward, a link "#…") loads nothing: the workspace goes there
   itself. popstate has chosen the document by then. */
window.addEventListener('hashchange',()=>{const id=idFromPath();if(id&&S.booted)goAnchor(id,anchorOf(location.hash));});
boot();
