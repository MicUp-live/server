import { CODE_SAMPLES, DEVELOPER_ENDPOINTS } from '../../../web/src/pages/developerApiData.js'

function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

const UPLOAD_HEADER_LAYOUTS = [
  {
    format: 'CSV (.csv)',
    headers: 'Artist, Title, Disc, Source, Genre, Video URL, Location',
    notes:
      'Comma-separated spreadsheet. Artist and Title are required. Add Source (or Publisher / Provider / Brand), Disc, and Video URL so singers can distinguish versions. Location stays private.',
  },
  {
    format: 'TSV / Delimited Text (.tsv, .txt)',
    headers: 'Artist\\tTitle\\tDisc\\tSource\\tGenre\\tVideo URL\\tLocation',
    notes:
      'Tab-, semicolon-, or pipe-separated text files. Common header aliases (e.g. Song, DiskID, Disc ID, BookID, Tags) are auto-mapped and editable before import; file path columns stay private.',
  },
  {
    format: 'VirtualDJ XML (database.xml)',
    headers: '<Song FilePath="..."><Tags Author="..." Title="..." Genre="..." Label="..." Flag="32" /></Song>',
    notes:
      'Standard VirtualDJ database.xml schema. Filters hybrid libraries to karaoke tracks automatically and reads optional Label into Source when present.',
  },
  {
    format: 'Local Folder Scan',
    headers: 'Disc - Artist - Title.zip (or Artist - Title.mp3)',
    notes: 'Scans file names locally in your browser using a selectable naming pattern. Media files are never uploaded.',
  },
]

export const SHORT_WALKTHROUGH_TITLES = {
  'first-visit-and-account': 'First Visit & Passkeys',
  'doors-open': 'Opening Night Setup',
  'queue-lifecycle': 'Live Karaoke Night',
  'show-policies': 'Swaps, Deferral & Settings',
  'fair-priority-rotation': 'Fair Priority & Weights',
  'round-robin-and-admission': 'Round Robin & Limits',
  'host-reorder-and-reconnection': 'Reorder, Reconnect & Restart',
  'kiosk-patron-session': 'Venue Tablet Kiosk',
  'favorites-and-edge-cases': 'Favorites, Write-Ins & Cancel',
  'songbook-catalog-management': 'Songbook CRUD & Sharing',
  'songbook-import-management': 'CSV Import & Replacement',
  'account-privacy': 'Data Export & Deletion',
}

function renderUploadHeadersGuide() {
  const rows = UPLOAD_HEADER_LAYOUTS.map(
    (row) => `<tr>
      <td><strong>${escapeHtml(row.format)}</strong></td>
      <td><code>${escapeHtml(row.headers)}</code></td>
      <td>${escapeHtml(row.notes)}</td>
    </tr>`
  ).join('\n')

  return `<div class="upload-guide">
    <h3>Suggested Header Layouts for File Uploads</h3>
    <p>
      MicUp detects delimiters and common column headers automatically, and lets you adjust column mappings in the Upload Assistant.
      For <code>.csv</code> / <code>.tsv</code> files, include <code>Source</code> (or <code>Publisher</code> / <code>Provider</code>) and <code>Disc</code> so multi-version songs display clearly in the singer request picker:
    </p>
    <div class="table-scroll">
      <table class="docs-table">
        <thead>
          <tr>
            <th>File Type</th>
            <th>Suggested Headers / Structure</th>
            <th>Mapping Notes</th>
          </tr>
        </thead>
        <tbody>
          ${rows}
        </tbody>
      </table>
    </div>
  </div>`
}

function renderDeveloperCodeTabs() {
  const langs = [
    { key: 'curl', label: 'cURL (CLI)', heading: 'Bash / cURL Integration' },
    { key: 'python', label: 'Python 3', heading: 'Python 3 Polling Loop' },
    { key: 'csharp', label: 'C# (.NET)', heading: 'C# / .NET Desktop Client Service' },
  ]

  const buttons = langs
    .map(
      (lang, idx) => `<button
        type="button"
        role="tab"
        id="tab-${lang.key}"
        aria-controls="panel-${lang.key}"
        aria-selected="${idx === 0 ? 'true' : 'false'}"
        class="docs-tab-btn${idx === 0 ? ' active' : ''}"
        data-tab-target="panel-${lang.key}"
      >${escapeHtml(lang.label)}</button>`
    )
    .join('\n')

  const panels = langs
    .map((lang, idx) => {
      const code = CODE_SAMPLES[lang.key] || ''
      return `<div
        id="panel-${lang.key}"
        role="tabpanel"
        aria-labelledby="tab-${lang.key}"
        class="docs-code-block docs-tab-panel"
        ${idx === 0 ? '' : 'hidden'}
      >
        <div class="docs-code-header">
          <span>${escapeHtml(lang.heading)}</span>
          <button type="button" class="docs-code-copy-btn" data-copy="${escapeHtml(code)}">Copy</button>
        </div>
        <pre class="docs-code"><code>${escapeHtml(code)}</code></pre>
      </div>`
    })
    .join('\n')

  return `<div class="docs-code-tabs" data-code-tabs>
    <div class="docs-tabs-header" role="tablist" aria-label="Code integration language examples">
      ${buttons}
    </div>
    ${panels}
  </div>`
}

function renderEndpointsList() {
  const rows = DEVELOPER_ENDPOINTS.map(
    (ep) => `<div class="docs-endpoint-row">
      <span class="method-badge ${escapeHtml(ep.method.toLowerCase())}">${escapeHtml(ep.method)}</span>
      <span class="docs-endpoint-path">${escapeHtml(ep.path)}</span>
      <span class="docs-endpoint-scope">${escapeHtml(ep.scope)}</span>
      <span class="docs-endpoint-desc">${escapeHtml(ep.desc)}</span>
    </div>`
  ).join('\n')

  return `<div class="docs-endpoint-list">${rows}</div>`
}

export const REFERENCE_PAGES = [
  {
    slug: 'quickstart',
    title: 'Quick Start Guide',
    group: 'Getting Started',
    audience: 'Hosts & Singers',
    summary:
      'Go from a folder or spreadsheet of karaoke tracks to a live QR songbook and TV stage board in minutes.',
    relatedWalkthroughs: ['first-visit-and-account', 'doors-open'],
    bodyHtml: `
      <p>
        MicUp.live turns messy karaoke binders and spreadsheets into an instant, searchable mobile songbook that singers access directly on their phones.
      </p>

      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">For Karaoke Hosts (KJs)</div>
          <p class="docs-card-desc">
            Create an account with a Biometric Passkey or password, upload your song library from <code>.csv</code>, <code>.tsv</code>, VirtualDJ <code>database.xml</code>, or a local folder, and launch your show with a custom Show Code.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">For Singers (Zero-App)</div>
          <p class="docs-card-desc">
            Singers scan the TV screen QR code or enter the Show Code (e.g. <code>OMALLEY</code>). No app download and no login wall are required to search and submit requests.
          </p>
        </div>
      </div>

      <div class="docs-steps">
        <div class="docs-step-card">
          <div class="docs-step-number">1</div>
          <div class="docs-step-body">
            <h4>Create Your Host Account</h4>
            <p>Head to <a href="/login">Sign In / Register</a>. MicUp supports 1-tap Biometric Passkeys (Face ID, Touch ID, Windows Hello) and standard email/password authentication.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">2</div>
          <div class="docs-step-body">
            <h4>Import Your Songbook Catalog</h4>
            <p>Navigate to <strong>Songbooks</strong> and drag &amp; drop your catalog file (<code>.csv</code>, <code>.tsv</code>, <code>.txt</code>, VirtualDJ <code>database.xml</code>, or a local karaoke folder). Your catalog is deduplicated and indexed in seconds.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">3</div>
          <div class="docs-step-body">
            <h4>Launch Show &amp; TV Stage Display</h4>
            <p>From <strong>Songbooks</strong>, click <strong>&ldquo;Start Show&rdquo;</strong> on your library (or open <strong>Live Queue</strong> and click <strong>&ldquo;Create Show&rdquo;</strong>). The <strong>&ldquo;Create a Karaoke Show&rdquo;</strong> modal opens with your songbook preselected. Set your show title, venue, and memorable Show Code (e.g. <code>THEPUB</code>), pick your rotation style, and click <strong>&ldquo;Launch Show&rdquo;</strong> to enter the live queue. From there, launch the full-screen TV Stage Display on the venue screen.</p>
          </div>
        </div>
      </div>

      <div class="docs-callout tip">
        <div>
          <strong>Singer Repertoire Memory:</strong> When singers star favorites or pick pitch transposition (e.g. <code>-1♭</code>), their preferences are saved in their browser&apos;s local storage. They persist across MicUp shows on the same device and browser as long as browser storage remains available, with no account creation required.
        </div>
      </div>
    `,
  },
  {
    slug: 'kj-guide',
    title: 'KJ Host Operations & Live Queue',
    group: 'Host Operations',
    audience: 'Hosts (KJs)',
    summary:
      'Stage control, request triage, pitch transposition badges, optional write-ins, and rotation modes in the Live Queue Command Center.',
    relatedWalkthroughs: [
      'queue-lifecycle',
      'show-policies',
      'fair-priority-rotation',
      'round-robin-and-admission',
      'host-reorder-and-reconnection',
    ],
    bodyHtml: `
      <p>
        The Live Queue Command Center (<code>/kj/queue</code>) gives you complete stage control during a live show:
      </p>

      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">Call to Stage &amp; Stage Promotion</div>
          <p class="docs-card-desc">
            Promote singers to the stage with one click. When singers keep the songbook visible and connected in their browser, MicUp displays real-time stage badges, with browser notifications delivered if supported and permitted.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Bump &amp; Rotation Reordering</div>
          <p class="docs-card-desc">
            Fairness matters. Use the <strong>Bump Up</strong> and <strong>Bump Down</strong> buttons to effortlessly adjust rotation order without losing track of waiting times.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Pitch Transpose Badges</div>
          <p class="docs-card-desc">
            Singer key requests (from <code>-3♭</code> to <code>+3♯</code>) appear highlighted in high-contrast amber tags so you can set your player&apos;s pitch slider before starting the track.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Performance History &amp; Sung Logs</div>
          <p class="docs-card-desc">
            Marking songs as sung logs them to the show&apos;s &ldquo;Songs Sung Tonight&rdquo; history, allowing singers to browse what&apos;s been performed with 1-click re-requests.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Optional Write-In Requests</div>
          <p class="docs-card-desc">
            Enable <strong>Allow Write-In Requests</strong> in Show Settings to let singers request songs missing from your catalog, complete with a <code>Write-In</code> badge and 1-click YouTube search link in your queue.
          </p>
        </div>
      </div>

      <div class="docs-callout note">
        <div>
          <strong>Pause Requests:</strong> Need a breather or reaching last call? Toggle <strong>&ldquo;Pause Requests&rdquo;</strong> in the queue header. Singers will still be able to browse songs and star favorites, but new request submissions are paused.
        </div>
      </div>

      <h3>Queue Rotation Modes</h3>
      <p>
        Choose how MicUp orders singer requests in your Show Settings or when creating a new show:
      </p>
      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">Fair Priority (Smart Weave)</div>
          <p class="docs-card-desc">
            Least-recently-sung fair interleaving. Places incoming requests by active cycle and how recently each singer performed—so latecomers weave in quickly without starving regulars who have been waiting—while protecting the top 3 stage positions (On Stage, On Deck, In the Hole). Hosts can also set private VIP boost or cooldown weights (never visible to singers or on the stage TV).
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Classic Round Robin</div>
          <p class="docs-card-desc">
            Distinct round tiers. When singers submit multiple tracks, songs stack cleanly into Round 1, Round 2, and Round 3. Advance rounds with one click or move singers between rounds as the night unfolds.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">First-Come, First-Served (FCFS)</div>
          <p class="docs-card-desc">
            Pure chronological order. Songs are added to the end of the line in the order received. You can adjust queue order at any time using Bump Up and Bump Down controls.
          </p>
        </div>
      </div>
    `,
  },
  {
    slug: 'catalogs',
    title: 'Songbook Catalogs & Software Imports',
    group: 'Host Operations',
    audience: 'Hosts (KJs)',
    summary:
      'Supported spreadsheet, VirtualDJ, and folder formats, recommended upload headers, additive vs. replacement imports, and client-side search.',
    relatedWalkthroughs: ['songbook-catalog-management', 'songbook-import-management'],
    bodyHtml: `
      <p>
        MicUp eliminates manual catalog entry with automatic software profile detection and intelligent deduplication:
      </p>

      <h3>Supported File Types &amp; Import Methods</h3>
      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">CSV Spreadsheets (.csv)</div>
          <p class="docs-card-desc">Comma-separated files exported from spreadsheets or karaoke managers. Common headers like <code>Artist</code>, <code>Title</code>, <code>Disc</code>, <code>Source</code>, <code>Genre</code>, and <code>Video URL</code> are auto-mapped.</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">TSV &amp; Delimited Text (.tsv / .txt)</div>
          <p class="docs-card-desc">Tab-, semicolon-, or pipe-separated text catalogs with automatic delimiter detection and customizable column mapping.</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">VirtualDJ XML (database.xml)</div>
          <p class="docs-card-desc">Direct import of VirtualDJ&apos;s <code>database.xml</code>. Automatically filters hybrid DJ/KJ libraries to karaoke tracks (<code>Flag=&quot;32&quot;</code>, <code>.cdg</code>, or karaoke genre).</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Local Folder Scan</div>
          <p class="docs-card-desc">Scans local karaoke folder file names directly in the browser using configurable naming patterns; audio and video files are never uploaded.</p>
        </div>
      </div>

      ${renderUploadHeadersGuide()}

      <h3>Additive Imports vs. Replacement Catalogs</h3>
      <p>
        MicUp distinguishes between additive imports and replacement catalogs:
      </p>
      <ul>
        <li>
          <strong>Additive Imports:</strong> Uploading new spreadsheet rows or files merges incoming tracks into your existing songbook, keeping previously imported tracks and custom entries part of the searchable catalog.
        </li>
        <li>
          <strong>Replacement Catalogs:</strong> Uploading a full replacement export publishes only the tracks contained in the new file as the active searchable catalog. Omitted tracks are excluded from future catalog search without altering songs already submitted in active queues, performance histories, or singer favorites.
        </li>
        <li>
          <strong>Deduplication:</strong> MicUp normalizes track names, cleans noisy metadata tags, and matches manufacturer disc codes while preventing duplicate entries within the published catalog.
        </li>
      </ul>

      <div class="docs-callout tip">
        <div>
          <strong>Client-Side Search &amp; Background Imports:</strong> MicUp search is powered by <code>MiniSearch</code> running in an in-browser Web Worker. Once the catalog downloads, search queries run locally on the singer&apos;s device without server round-trips for each keystroke. When uploading new catalogs, once the upload completes and is accepted by the server, catalog processing and indexing run independently in the background.
        </div>
      </div>
    `,
  },
  {
    slug: 'collaboration',
    title: 'Songbook Collaboration',
    group: 'Host Operations',
    audience: 'Host Teams',
    summary:
      'Share a master songbook across multiple KJs with separate Edit catalog and Host shows permissions.',
    relatedWalkthroughs: ['songbook-catalog-management'],
    bodyHtml: `
      <p>
        Share a single master songbook (private or public) across a team of KJs without sharing passwords or mixing up live show queues. Every songbook keeps one permanent owner, and every show belongs to the host who started it.
      </p>
      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">Edit catalog</div>
          <p class="docs-card-desc">
            Allows a collaborator to view managed song data, add/edit/remove tracks, run imports and syncs, and use catalog-wide tools. Does not allow renaming, changing visibility, managing access, or deleting the book.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Host shows</div>
          <p class="docs-card-desc">
            Allows a collaborator to start and run their own independent shows from the book (even when private) with their own join codes, queues, and OpenKJ keys. Hosting-only collaborators cannot modify the catalog.
          </p>
        </div>
      </div>
      <ul>
        <li><strong>Email invitations:</strong> Open <strong>Manage Access</strong> on any owned songbook to send a single-use, 7-day acceptance link. Recipients must sign in with a verified Host account matching the invited email.</li>
        <li><strong>Revocation:</strong> Removing <em>Edit catalog</em> blocks new edits immediately (an import already accepted for background processing can finish). Removing <em>Host shows</em> blocks new shows, reassignments, and restarting ended shows while allowing any currently active or paused show to finish.</li>
        <li><strong>Owner-controlled deletion:</strong> Collaborators can never block an owner from deleting a songbook. If another host has shows linked to the book, the owner sees a confirmation prompt before ending and detaching those shows—preserving each host&apos;s event and queue history until they pick a replacement songbook.</li>
      </ul>
    `,
  },
  {
    slug: 'openkj',
    title: 'OpenKJ Software Integration',
    group: 'Software Sync',
    audience: 'OpenKJ Hosts',
    summary:
      'Connect OpenKJ desktop directly to MicUp using your private Venue Key to sync catalogs and intake singer requests.',
    relatedWalkthroughs: [],
    bodyHtml: `
      <p>
        If you run the popular open-source <strong>OpenKJ</strong> karaoke hosting software, MicUp.live provides a native, protocol-compatible drop-in remote request backend!
      </p>

      <div class="docs-steps">
        <div class="docs-step-card">
          <div class="docs-step-number">1</div>
          <div class="docs-step-body">
            <h4>Find Your Venue Key in Show Settings</h4>
            <p>Open your show at <code>/kj/queue</code>. Click <strong>Show Settings</strong> to find your private <strong>Venue Key</strong> under the <strong>OpenKJ Desktop Software Sync</strong> card.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">2</div>
          <div class="docs-step-body">
            <h4>Configure OpenKJ Remote Service</h4>
            <p>In the OpenKJ desktop application, open <strong>Settings</strong> &gt; <strong>Remote Request Service</strong>. Choose custom server and enter the MicUp endpoint:</p>
            <div class="docs-code-block">
              <div class="docs-code-header">
                <span>OpenKJ Remote Endpoint</span>
                <button type="button" class="docs-code-copy-btn" data-copy="https://micup.live/api/v1/openkj">Copy</button>
              </div>
              <pre class="docs-code"><code>https://micup.live/api/v1/openkj</code></pre>
            </div>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">3</div>
          <div class="docs-step-body">
            <h4>Enter Venue Key &amp; Connect</h4>
            <p>Click <strong>Copy Key</strong> in Show Settings and paste it into the <strong>Venue ID / Key</strong> field in OpenKJ. From OpenKJ, you can upload your song database to MicUp, retrieve incoming singer requests into your desktop queue, and toggle whether the show is accepting requests. (Note: Catalog synchronization is one-way from OpenKJ to MicUp; songs added or edited in MicUp are not pushed back into OpenKJ&apos;s local database.) If a key is ever compromised, click <strong>Rotate</strong> in Show Settings to generate a new key and revoke the old one immediately.</p>
          </div>
        </div>
      </div>

      <div class="docs-callout tip">
        <div>
          <strong>Security &amp; Isolation:</strong> MicUp requires private, revocable Integration Keys (<code>okj_&lt;event_id&gt;_&lt;secret&gt;</code>) for all OpenKJ remote requests. Public Show Codes and public event identifiers cannot be used to modify your queue, clear song databases, or change host settings, keeping administrative controls isolated from public participants.
        </div>
      </div>
    `,
  },
  {
    slug: 'virtualdj',
    title: 'VirtualDJ (database.xml) Import',
    group: 'Software Sync',
    audience: 'VirtualDJ Hosts',
    summary:
      'Import VirtualDJ karaoke catalogs directly in your browser without CSV exports or plugins.',
    relatedWalkthroughs: ['songbook-import-management'],
    bodyHtml: `
      <p>
        MicUp parses <strong>VirtualDJ&apos;s</strong> native <code>database.xml</code> directly in your browser &mdash; no CSV export or desktop plugin required.
      </p>

      <div class="docs-steps">
        <div class="docs-step-card">
          <div class="docs-step-number">1</div>
          <div class="docs-step-body">
            <h4>Locate Your <code>database.xml</code></h4>
            <p>
              On <strong>Windows</strong>, look in <code>Documents\\VirtualDJ\\database.xml</code>. On <strong>macOS</strong>, look in <code>~/Library/Application Support/VirtualDJ/database.xml</code>. If your karaoke tracks live on an external USB drive, check the <code>VirtualDJ\\database.xml</code> file on that drive as well.
            </p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">2</div>
          <div class="docs-step-body">
            <h4>Drop It Into Songbooks</h4>
            <p>
              Open <strong>Songbooks &rarr; Import / Sync &rarr; File Upload</strong> and drag in your <code>database.xml</code>. MicUp reads artist, title, genre, optional label, and file path locally without uploading any audio/video files.
            </p>
          </div>
        </div>
      </div>

      <div class="docs-callout tip">
        <div>
          <strong>Hybrid DJ + Karaoke Libraries:</strong> When your <code>database.xml</code> includes both DJ music and karaoke, MicUp automatically filters to karaoke tracks marked with VirtualDJ&apos;s karaoke flag (<code>Flag=&quot;32&quot;</code>), <code>.cdg</code>/<code>.kar</code>/<code>.kfn</code> extensions, or a <code>Karaoke</code> genre. If none are explicitly tagged, it falls back to <code>.zip</code> tracks.
        </div>
      </div>
    `,
  },
  {
    slug: 'developer-api',
    title: 'Developer REST API & Integrations',
    group: 'Software Sync',
    audience: 'Developers',
    summary:
      'Personal Access Tokens, conditional ?since=v polling, atomic queue updates, interactive Swagger UI, and OpenAPI downloads.',
    relatedWalkthroughs: ['first-visit-and-account'],
    bodyHtml: `
      <p>
        The MicUp Developer API enables third-party playback applications, desktop hosters, custom automation scripts, and venue hardware to intake live singer requests, update playback deck statuses, and manage show states programmatically.
      </p>

      <div class="docs-swagger-card">
        <div class="docs-swagger-info">
          <h4>Interactive OpenAPI &amp; Swagger Documentation</h4>
          <p>Test live endpoints interactively in your browser or import our official OpenAPI 3.0 specification into Postman, Insomnia, or code generators.</p>
        </div>
        <div class="docs-swagger-actions">
          <a href="/swagger.html" target="_blank" rel="noopener noreferrer" class="btn btn-primary btn-sm">Open Swagger UI</a>
          <a href="/openapi.json" download="openapi.json" class="btn btn-secondary btn-sm">openapi.json</a>
          <a href="/openapi.yaml" download="openapi.yaml" class="btn btn-secondary btn-sm">openapi.yaml</a>
        </div>
      </div>

      <h3>1. Creating &amp; Managing Developer API Keys</h3>
      <div class="docs-steps">
        <div class="docs-step-card">
          <div class="docs-step-number">1</div>
          <div class="docs-step-body">
            <h4>Open Account Settings</h4>
            <p>Click your profile avatar in the top-right header and select <strong>Developer API Keys</strong> under Account Settings.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">2</div>
          <div class="docs-step-body">
            <h4>Generate Personal Access Token</h4>
            <p>Enter a descriptive label for your key (e.g. <code>Stage Playback Deck</code> or <code>Booth Controller</code>) and click <strong>Generate Key</strong>.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">3</div>
          <div class="docs-step-body">
            <h4>Copy Raw Secret &amp; Store Securely</h4>
            <p>Your token starts with <code>mk_live_</code> followed by 32 hex characters. The raw secret is shown <strong>only once</strong> upon creation and is never stored in plaintext. Copy it immediately into your desktop player or script configuration.</p>
          </div>
        </div>
      </div>

      <h3>2. Authentication</h3>
      <p>
        Authenticate all HTTP requests by including your token in the standard <code>Authorization</code> header:
      </p>
      <div class="docs-code-block">
        <div class="docs-code-header">
          <span>HTTP Header</span>
          <button type="button" class="docs-code-copy-btn" data-copy="Authorization: Bearer mk_live_YOUR_KEY_HERE">Copy</button>
        </div>
        <pre class="docs-code"><code>Authorization: Bearer mk_live_YOUR_KEY_HERE</code></pre>
      </div>

      <h3>3. High-Efficiency Conditional Polling (<code>?since=v</code>)</h3>
      <p>
        To eliminate unnecessary bandwidth and compute overhead during live shows, desktop clients poll using a monotonic version counter:
      </p>
      <ul>
        <li>
          <strong>Host Queue Intake:</strong> Poll <code>GET /api/v1/events/{id}/requests?since={queue_version}</code> (requires <code>requests:read</code> scope) every 3 to 5 seconds to receive all 6 request statuses (<code>pending</code>, <code>accepted</code>, <code>up_next</code>, <code>completed</code>, <code>rejected</code>, <code>cancelled</code>) and singer notes for your host playback deck.
        </li>
        <li>
          <strong>Public Stage Rotation:</strong> Poll <code>GET /api/v1/events/{id}/queue?since={queue_version}</code> (public, no auth) to display active rotation tracks (<code>accepted</code> and <code>up_next</code> only; private fields like notes and decline reasons omitted).
        </li>
        <li>
          <strong>Monotonic 204 Responses:</strong> When the queue is unchanged (<code>since == queue_version</code>), MicUp immediately returns <strong><code>204 No Content</code></strong> with <strong>0 payload bytes</strong> and the current <code>X-Queue-Version</code> header.
        </li>
        <li>
          <strong>Atomic Concurrency:</strong> Send <code>expected_queue_version</code> on <code>PATCH /api/v1/events/{id}/requests/{rid}</code> or reorders to commit mutations and version increments together. Stale preconditions return <strong><code>409 Conflict</code></strong> without applying changes.
        </li>
      </ul>

      <h3>4. Code Integration Examples</h3>
      ${renderDeveloperCodeTabs()}

      <h3>5. Core REST Endpoints</h3>
      ${renderEndpointsList()}
    `,
  },
  {
    slug: 'stage-kiosk',
    title: 'TV Stage Display & Kiosk Mode',
    group: 'Venue Hardware',
    audience: 'Venues & Hosts',
    summary:
      'Run secondary venue TVs with live stage motion and QR codes, or set up a self-resetting walk-up tablet kiosk.',
    relatedWalkthroughs: ['kiosk-patron-session', 'doors-open'],
    bodyHtml: `
      <p>
        Turn any secondary monitor, bar television, or tablet into a professional stage display.
      </p>

      <h3>TV Stage Display (<code>/stage/event/:id</code>)</h3>
      <ul>
        <li><strong>Live High-Contrast QR Code:</strong> Large on-screen QR code allows singers in the crowd to scan the songbook from across the room.</li>
        <li><strong>Live Stage Ticker:</strong> Highlights who is currently singing, who is on deck, and who is up next.</li>
        <li><strong>Stage Shift Motion &amp; Glow:</strong> Delivers high-energy visual feedback (card shake and neon bloom) whenever the queue updates or a singer is promoted, catching the room&apos;s attention with zero PA audio conflicts.</li>
        <li><strong>Designed for Secondary Screens:</strong> High-contrast layout optimized for venue TVs, projectors, or secondary monitors. (Configure your operating system or device settings to prevent screen sleep during shows.)</li>
      </ul>

      <h3>Walk-Up Kiosk Mode (<code>/kiosk/event/:id</code>)</h3>
      <ul>
        <li><strong>Touchscreen Optimized:</strong> Designed for an iPad or tablet placed at the host desk for patrons who prefer not to use their personal phones.</li>
        <li><strong>Host PIN Security:</strong> Exiting kiosk mode to access show management or navigation requires entering the host PIN (verified securely by the server).</li>
        <li><strong>Inactivity Reset:</strong> Automatically clears searches, singer names, and open modals after 45 seconds of inactivity to protect singer privacy between walk-up patrons.</li>
      </ul>
    `,
  },
  {
    slug: 'obs-studio',
    title: 'OBS Studio Integration (Experimental)',
    group: 'Venue Hardware',
    audience: 'Hosts',
    summary:
      'Experimental: run a 3-scene Studio Mode show with Stage background music, transparent overlays, and the Custom Browser Dock.',
    relatedWalkthroughs: ['doors-open', 'queue-lifecycle', 'favorites-and-edge-cases'],
    bodyHtml: `
      <div class="docs-callout note">
        <div>
          <strong>Experimental:</strong> MicUp&apos;s OBS Studio overlays, Custom Browser Dock, and WebSocket Studio Mode controls are in early testing. Keep a backup Stage TV tab handy until you&apos;ve tested your scene layout in rehearsal.
        </div>
      </div>

      <p>
        Pair MicUp.live with <strong>OBS Studio</strong> (v28+) to run your venue TV or projector from a single laptop—combining MicUp&apos;s Stage Display, background intermission music, transparent live overlays, and a built-in host queue dock.
      </p>

      <h3>1. Recommended 3-Scene Studio Mode Layout</h3>
      <p>
        Enable <strong>Studio Mode</strong> in OBS so you can queue the next singer&apos;s track silently in <strong>Preview</strong> while the room watches <strong>Program</strong>.
      </p>
      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">Stage (Intermission &amp; Walk-Up)</div>
          <p class="docs-card-desc">
            Full-screen Browser Source pointed at <code>/stage/event/:id</code> (1920&times;1080) plus your background music. MicUp&apos;s Stage view already covers Waiting/Welcome, On Stage, Up Next rotation, Requests Paused, Host Announcements, and Show Ended states—filling the 15&ndash;30 second walk-up gap with zero dead air.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Deck A (Primary Playback)</div>
          <p class="docs-card-desc">
            Window Capture or Display Capture of your karaoke player or browser tab, layered with transparent MicUp overlays (<code>/now-playing</code>, <code>/ticker</code>, <code>/alerts</code>) on top.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Deck B (Optional Second Deck)</div>
          <p class="docs-card-desc">
            Optional second playback scene so you can cue back-to-back singers without interruption. Leave <strong>Deck B</strong> blank in MicUp&apos;s OBS bar if you prefer a simpler 2-scene <code>Stage</code> &harr; <code>Deck A</code> workflow.
          </p>
        </div>
      </div>

      <h3>2. Background Music Without Dead Air</h3>
      <ul>
        <li><strong>Scope audio to Stage only:</strong> Place your background music source inside the <strong>Stage</strong> scene—never as a Global Audio Device in OBS Settings—so it fades out automatically when you transition to <code>Deck A</code> or <code>Deck B</code>.</li>
        <li><strong>VLC Video Source (local playlist):</strong> Add a VLC Video Source to <code>Stage</code> and set Visibility Behavior to <em>Pause when not visible, unpause when visible</em>.</li>
        <li><strong>Spotify / Apple Music:</strong> Add an <strong>Application Audio Capture (BETA)</strong> source inside <code>Stage</code> targeting your music player app.</li>
        <li><strong>Smooth 1000&ndash;1500ms Fade:</strong> Set your OBS Scene Transition to <strong>Fade</strong> with a <strong>1000&ndash;1500ms</strong> duration so background music crossfades cleanly during walk-ups and applause.</li>
      </ul>

      <h3>3. Custom Browser Dock &amp; WebSocket Control</h3>
      <div class="docs-steps">
        <div class="docs-step-card">
          <div class="docs-step-number">1</div>
          <div class="docs-step-body">
            <h4>Copy Your OBS URLs from Live Queue</h4>
            <p>Open your show in <code>/kj/queue</code>, open the <strong>Show tools (&hellip;)</strong> menu (or <strong>Show Settings</strong>), and click <strong>OBS Studio URLs</strong> to copy your Dock, Stage, and Overlay links.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">2</div>
          <div class="docs-step-body">
            <h4>Add the Custom Browser Dock</h4>
            <p>In OBS, go to <strong>Docks &rarr; Custom Browser Docks&hellip;</strong>, name it <code>MicUp Queue</code>, and paste your <code>/kj/queue/event/:id?dock=1</code> URL. Every queue row includes a 1-click Copy button for fast player searches.</p>
          </div>
        </div>
        <div class="docs-step-card">
          <div class="docs-step-number">3</div>
          <div class="docs-step-body">
            <h4>Enable OBS WebSocket Server (OBS 28+)</h4>
            <p>Open <strong>Tools &rarr; WebSocket Server Settings</strong>, check <strong>Enable WebSocket server</strong> (default port <code>4455</code>, <code>ws://127.0.0.1:4455</code>), and connect from the collapsible <strong>OBS Studio</strong> bar inside the dock.</p>
          </div>
        </div>
      </div>

      <div class="docs-callout note">
        <div>
          <strong>OBS Dock Sign-In (No Passkeys in OBS CEF):</strong> OBS&apos;s built-in browser (CEF) does not support biometric passkeys. Sign into the dock using your email and password. If your host account was created with a passkey only, open <strong>Account Settings</strong> in a regular browser first and set a password.
        </div>
      </div>

      <h3>4. Transparent Overlays for Deck Scenes</h3>
      <ul>
        <li><strong>Now Playing Lower-Third (<code>/overlay/:eventId/now-playing</code>):</strong> Slides in when a singer is called to stage or when the deck scene goes live, then fades out after 12 seconds. Add <code>?duration=0</code> to keep it visible the entire song.</li>
        <li><strong>Rotation Ticker (<code>/overlay/:eventId/ticker?pos=bottom</code>):</strong> Compact strip showing the join code, scannable QR, and upcoming singers (supports <code>?pos=top</code> and <code>?limit=4</code>).</li>
        <li><strong>On-Deck Alerts (<code>/overlay/:eventId/alerts</code>):</strong> Brief top-right toast whenever a singer moves into <code>ON DECK</code>. Add <code>?joined=1</code> to also announce newly accepted queue joins.</li>
      </ul>

      <div class="docs-callout tip">
        <div>
          <strong>Keep &ldquo;Shutdown source when not visible&rdquo; UNCHECKED</strong> on <code>/now-playing</code> and <code>/alerts</code> Browser Sources so their timers and queue state stay warm across scene transitions.
        </div>
      </div>

      <h3>5. Write-In Submissions &amp; Playback Workarounds</h3>
      <div class="docs-callout tip">
        <div>
          <strong>Use Write-In Submissions for Online Videos:</strong> Enable <strong>Allow Write-In Requests</strong> in Show Settings so singers can request songs outside your local library. Write-ins appear with a <code>Write-in</code> badge and a 1-click <strong>Find track</strong> YouTube search link in your host queue.
        </div>
      </div>
      <ul>
        <li><strong>Local CDG+MP3 &amp; Pitch Control:</strong> OBS has no native CDG+MP3 decoder or semitone pitch shifter. Play local tracks in <strong>OpenKJ</strong>, <strong>KaraFun</strong>, or <strong>VLC</strong> and capture that window in <code>Deck A</code> / <code>Deck B</code>.</li>
        <li><strong>Do NOT log into YouTube inside an OBS Browser Source:</strong> Google blocks sign-in inside OBS&apos;s embedded CEF browser. Instead, sign into your YouTube Premium account in a normal <strong>Chrome, Edge, or Firefox</strong> window and capture that window in OBS (on Windows, set Window Capture Method to <strong>Windows 10 (1903 and up)</strong> to avoid black frames). That keeps playback ad-free, preserves browser pitch-shift extensions, and lets you use MicUp&apos;s 1-click YouTube search links cleanly.</li>
        <li><strong>Manual vs. Auto Return to Stage:</strong> When capturing Chrome, KaraFun, or OpenKJ via Window Capture, OBS cannot tell when a song ends—click <strong>Back to Stage</strong> in the dock when the singer finishes (which also lets you ride applause). Only OBS-native Media/VLC Sources emit a playback-ended event, which you can opt into in the OBS bar settings.</li>
      </ul>
    `,
  },
  {
    slug: 'singers',
    title: 'Singer Experience & Repertoire Memory',
    group: 'Singer Features',
    audience: 'Singers',
    summary:
      'Zero-app mobile browsing, starred favorites, saved pitch transposition preferences, and live stage alerts.',
    relatedWalkthroughs: ['favorites-and-edge-cases', 'doors-open', 'first-visit-and-account'],
    bodyHtml: `
      <p>
        MicUp is designed with a <strong>Zero-Friction, Zero-App Wall</strong> philosophy for singers:
      </p>

      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">Instant Mobile Load</div>
          <p class="docs-card-desc">Fast page loads via global CDN edge caching. No downloading app store bundles or waiting for SMS verification codes.</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Universal Favorites</div>
          <p class="docs-card-desc">Starring a song or artist saves it to that device&apos;s browser storage. When attending another MicUp show in the same browser, favorites remain highlighted without needing an account.</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Pitch Transposition Memory</div>
          <p class="docs-card-desc">Need Bohemian Rhapsody in <code>-2♭</code>? The singer selects their key preference once, and MicUp remembers that setting in their browser for future requests of that song.</p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Live Stage Alerts</div>
          <p class="docs-card-desc">On-screen stage status alerts update while the songbook page is visible and connected, with browser notifications delivered if supported and permitted.</p>
        </div>
      </div>
    `,
  },
  {
    slug: 'faq',
    title: 'Troubleshooting & Frequently Asked Questions',
    group: 'Support',
    audience: 'All Users',
    summary:
      'Answers on spotty venue Wi-Fi, password resets, visual TV alerts, VirtualDJ filtering, request privacy, and Discord support.',
    relatedWalkthroughs: ['account-privacy'],
    bodyHtml: `
      <div class="docs-grid">
        <div class="docs-card">
          <div class="docs-card-title">What if the venue Wi-Fi is spotty?</div>
          <p class="docs-card-desc">
            MicUp downloads the published song catalog to the browser and indexes it locally using <code>MiniSearch</code>. Singers can continue searching and browsing even when Wi-Fi fluctuates. Submitting requests, receiving queue updates, checking host acceptance, and cancelling requests require an active connection; once reconnected, the browser automatically retries and catches up with the latest queue state.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">How do I reset my account password?</div>
          <p class="docs-card-desc">
            Go to the <a href="/login">Sign In</a> page and click <strong>&ldquo;Forgot password?&rdquo;</strong>. Enter your account email to receive a secure, 1-hour reset link.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">How does the TV Stage alert the room without sound?</div>
          <p class="docs-card-desc">
            In loud venue environments, audio chimes are easily drowned out or clash with the music PA. MicUp uses dynamic &ldquo;Stage Shift&rdquo; shake animations and neon pulse banners to catch crowd attention visually without requiring audio permissions.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Will VirtualDJ import my regular DJ music?</div>
          <p class="docs-card-desc">
            If your <code>database.xml</code> contains karaoke markers (<code>Flag=&quot;32&quot;</code>, <code>.cdg</code>/<code>.kar</code>/<code>.kfn</code> files, or <code>Karaoke</code> genre), MicUp automatically filters out non-karaoke DJ tracks during import.
          </p>
        </div>
        <div class="docs-card">
          <div class="docs-card-title">Can singers delete another person&apos;s request?</div>
          <p class="docs-card-desc">
            No. Each submitted request is issued a private cancellation token stored in that browser on the device. Presenting that token authorizes the singer to cancel the request, and the authenticated KJ host can also manage or remove requests from the live queue.
          </p>
        </div>
      </div>

      <div class="docs-discord-card">
        <div class="docs-discord-title">Need Help or Have Feature Feedback?</div>
        <p class="docs-discord-sub">
          Join the official MicUp.live Discord community to get fast host support, report bugs, or request features directly from the team.
        </p>
        <div>
          <a
            href="https://discord.gg/ZUPwCTWXSx"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-primary btn-sm docs-discord-btn"
          >
            Join Discord Support &nearr;
          </a>
        </div>
      </div>

      <div class="docs-actions">
        <a href="/login" class="btn btn-primary">Launch MicUp Host Dashboard</a>
        <a href="/" class="btn btn-secondary">Back to MicUp Home</a>
      </div>
    `,
  },
]

export const REFERENCE_SLUGS = new Set(REFERENCE_PAGES.map((p) => p.slug))
