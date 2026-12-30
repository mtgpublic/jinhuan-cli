// The headless browser cannot display a native file picker in the terminal.
// Keep the input element in this document. Only the terminal can supply a file.
((origin, mask, guide) => {
  if (window !== window.top || location.origin !== origin) return
  if (!sessionStorage.jhStarted) {
    if (mask) localStorage.setItem('blur', 'all')
    if (guide) localStorage.setItem('guideDone', '1')
    sessionStorage.jhStarted = '1'
  }
  // Older builds expose a direct-send button and only a short list excerpt.
  // Match the item to the rendered page before enabling any draft operation.
  let items = []
  const request = window.fetch.bind(window)
  window.fetch = async (...args) => {
    const response = await request(...args)
    const u = new URL(response.url || location.href)
    if (response.ok && u.origin === location.origin && u.pathname === '/api/chat/favorites') {
      items = (await response.clone().json().catch(() => ({}))).items || []
    }
    return response
  }
  function patchFavorites(list) {
    const rows = [...list.querySelectorAll('.cm-favorite-row')]
    if (rows.length !== items.length) return
    rows.forEach((row, i) => {
      let send = row.querySelector('button.btn:not(.cm-favorite-preview)')
      if (!send || send.disabled || send.title || send.dataset.draft) return
      const item = items[i]
      if (!item || item.unavailable || !Number.isSafeInteger(item.id) ||
          row.querySelector('.cm-favorite-text p')?.textContent !== (item.body || '附件消息')) return
      const original = send
      send = original.cloneNode(false)
      original.replaceWith(send)
      send.dataset.draft = '1'
      const preview = document.createElement('button')
      preview.className = 'btn jh-preview'
      preview.textContent = '全文'
      const full = document.createElement('div')
      full.style.cssText = 'flex-basis:100%;white-space:pre-wrap;overflow-wrap:anywhere'
      full.hidden = true
      row.insertBefore(preview, send)
      row.append(full)
      const hasFiles = !!item.attachments?.length
      send.textContent = hasFiles ? '终端填入' : '填入'
      const status = list.parentElement.querySelector('[role=status]')
      if (status) status.textContent = '填入后请检查草稿，附件将转到终端草稿。'
      async function load(fill) {
        if (!fill && !full.hidden) { full.hidden = true; return }
        const group = location.pathname
        const editor = document.querySelector('.cm-compose .rich-input')
        preview.disabled = send.disabled = true
        try {
          const base = '/api/chat/favorites/' + item.id
          const res = await request(base + '/media')
          if (!res.ok) throw Error()
          const detail = await res.json()
          let body = detail.body ?? item.body ?? ''
          if (detail.body == null && body.length >= 500) {
            const prepared = await request(base + '/prepare', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({nonce:crypto.randomUUID()})})
            if (!prepared.ok) throw Error()
            const data = await prepared.json()
            if (data.favorite.version !== detail.version) throw Error()
            body = data.body
          }
          if (!row.isConnected || location.pathname !== group || !editor?.isConnected) return
          if (!fill) { full.textContent = body || '仅附件'; full.hidden = false; return }
          if (hasFiles) {
            if (editor.value || document.querySelector('.cm-compose .tray:not([hidden])')) {
              status.textContent = '请先处理网页草稿'; return
            }
            window.jhFavorite = item.id
            return
          }
          editor.value += body
          editor.dispatchEvent(new Event('input', {bubbles:true}))
          list.parentElement.querySelector('[aria-label="关闭消息收藏"]')?.click()
          editor.focus()
        } catch { if (status) status.textContent = '读取失败，请重新打开收藏' }
        finally { preview.disabled = send.disabled = false }
      }
      preview.onclick = () => load(false)
      send.onclick = () => load(true)
    })
  }
  new MutationObserver(changes => {
    for (const change of changes) {
      if (change.target.matches?.('.cm-favorites-list')) patchFavorites(change.target)
    }
  }).observe(document, {subtree:true,childList:true})
  window.addEventListener('click', e => {
    const btn = e.target.closest?.('.cm-favorite-row button.btn')
    if (!btn || btn.title || btn.dataset.draft || !['发送','重试'].includes(btn.textContent)) return
    e.preventDefault()
    e.stopImmediatePropagation()
    btn.textContent = '请按 Ctrl+G 后用 F'
    btn.disabled = true
  }, true)
  let picker
  function guard(e) {
    const el = e.target.closest('.bs-compose,.cm-compose')?.querySelector('.rich-input,.bs-input')
    const text = el?.value || el?.textContent || ''
    if (/(?:[a-z]:[\\/]|file:\/\/|\\\\|^\s*["']?\/).+\.(?:png|jpe?g|gif|webp|bmp|heic|avif|tiff?|jfif|svg|webm|mp4|m4v|mov)\b/i.test(text)) {
      e.preventDefault()
      e.stopImmediatePropagation()
      window.jhBlocked = true
    }
  }
  window.addEventListener('click', e => {
    if (e.target.matches('input[type=file]')) {
      e.preventDefault()
      picker = e.target
    }
    if (e.target.closest('.cm-compose [title="发送"],.bs-compose [type=submit]')) guard(e)
  }, true)
  window.addEventListener('keydown', e => {
    if (e.key === 'Enter' && e.target.closest('.cm-compose,.bs-compose')) guard(e)
  }, true)
  window.jhState = () => {
    const favorite = window.jhFavorite || 0
    window.jhFavorite = 0
    const blocked = !!window.jhBlocked
    window.jhBlocked = false
    return {favorite, picker: !!picker?.isConnected, mask: localStorage.getItem('blur') === 'all',
      guide: !!localStorage.getItem('guideDone'), blocked, group: Number(location.pathname.match(/^\/chat\/(\d+)/)?.[1] || 0)}
  }
  window.jhChoose = file => {
    const el = picker
    picker = null
    if (!el?.isConnected || !file) return false
    const dt = new DataTransfer()
    dt.items.add(file)
    el.files = dt.files
    el.dispatchEvent(new Event('change', {bubbles: true}))
    return true
  }
})
