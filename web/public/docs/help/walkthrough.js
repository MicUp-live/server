(() => {
  // 1. Progressive-enhancement lightbox for screenshot links
  const links = document.querySelectorAll('a.shot-link');
  if (links.length && typeof HTMLDialogElement !== 'undefined') {
    const dialog = document.createElement('dialog');
    dialog.className = 'lightbox';
    dialog.setAttribute('aria-labelledby', 'lightbox-caption');
    dialog.innerHTML =
      '<div class="lightbox-bar"><strong id="lightbox-caption" class="lightbox-caption"></strong>' +
      '<button type="button" class="lightbox-close" aria-label="Close preview">Close</button></div>' +
      '<img class="lightbox-img" alt="" />';
    document.body.appendChild(dialog);

    const captionEl = dialog.querySelector('.lightbox-caption');
    const imgEl = dialog.querySelector('.lightbox-img');
    const closeBtn = dialog.querySelector('.lightbox-close');
    let lastTrigger = null;

    const closeDialog = () => {
      if (dialog.open) dialog.close();
      if (lastTrigger && typeof lastTrigger.focus === 'function') lastTrigger.focus();
    };

    closeBtn.addEventListener('click', closeDialog);
    dialog.addEventListener('click', (e) => {
      if (e.target === dialog) closeDialog();
    });
    dialog.addEventListener('cancel', () => {
      if (lastTrigger && typeof lastTrigger.focus === 'function') {
        requestAnimationFrame(() => lastTrigger.focus());
      }
    });

    links.forEach((link) => {
      link.addEventListener('click', (e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        const img = link.querySelector('img');
        if (!img) return;
        e.preventDefault();
        lastTrigger = link;
        imgEl.src = link.getAttribute('href') || img.src;
        imgEl.alt = img.alt || '';
        captionEl.textContent = img.alt || 'Screenshot preview';
        dialog.showModal();
        closeBtn.focus();
      });
    });
  }

  // 2. Sidebar filter across Reference Guides & Visual Walkthroughs
  document.querySelectorAll('.sidebar-search').forEach((input) => {
    const navRoot = input.closest('aside, details');
    if (!navRoot) return;
    input.addEventListener('input', () => {
      const q = input.value.trim().toLowerCase();
      navRoot.querySelectorAll('.sidebar-group').forEach((group) => {
        let visibleCount = 0;
        group.querySelectorAll('.sidebar-link').forEach((link) => {
          const match = !q || (link.textContent || '').toLowerCase().includes(q);
          const li = link.closest('li') || link;
          li.hidden = !match;
          if (match) visibleCount++;
        });
        group.hidden = visibleCount === 0;
      });
    });
  });

  // 3. Copy-to-clipboard buttons for endpoints & code snippets
  document.querySelectorAll('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const text = btn.getAttribute('data-copy') || '';
      if (!navigator.clipboard || !text) return;
      navigator.clipboard.writeText(text).then(() => {
        const prev = btn.textContent;
        btn.textContent = 'Copied!';
        setTimeout(() => { btn.textContent = prev; }, 1800);
      }).catch(() => {});
    });
  });

  // 4. Accessible code sample language tabs
  document.querySelectorAll('[data-code-tabs]').forEach((tabs) => {
    const buttons = tabs.querySelectorAll('[role="tab"]');
    const panels = tabs.querySelectorAll('[role="tabpanel"]');
    buttons.forEach((btn) => {
      btn.addEventListener('click', () => {
        const targetId = btn.getAttribute('data-tab-target');
        buttons.forEach((b) => {
          const active = b === btn;
          b.classList.toggle('active', active);
          b.setAttribute('aria-selected', active ? 'true' : 'false');
        });
        panels.forEach((panel) => {
          panel.hidden = panel.id !== targetId;
        });
      });
    });
  });
})();
