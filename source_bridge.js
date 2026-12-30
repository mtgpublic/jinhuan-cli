// The headless browser cannot display a native file picker in the terminal.
// Keep the input element in this document. Only the terminal can supply a file.
((origin, mask, guide) => {
  if (location.origin !== origin) return
  // Native select popups are drawn outside the captured browser surface.
  // Render the same choices in this document, including same-origin game frames.
  window.addEventListener('mousedown', e => {
    const el = e.composedPath()[0]
    if (e.button !== 0 || !(el instanceof HTMLSelectElement) || el.multiple || el.size > 1 || el.matches(':disabled')) return
    e.preventDefault()
    const box = document.createElement('dialog')
    box.className = 'jh-options'
    box.style.cssText = 'margin:auto;padding:10px;max-height:85vh;max-width:90vw;min-width:min(240px,80vw);overflow:auto;background:#102029;color:#fff;border:1px solid #6dcfc1;border-radius:8px'
    const append = (label, run) => {
      const b = document.createElement('button')
      b.type = 'button'
      b.style.cssText = 'display:block;width:100%;min-height:40px;height:auto;font:16px sans-serif;padding:8px;text-align:left;color:inherit;background:transparent;border:0'
      b.textContent = label
      b.onclick = run
      box.append(b)
      return b
    }
    append('取消', () => box.close())
    for (const option of el.options) {
      if (option.hidden || option.parentElement.hidden) continue
      const b = append((option.selected ? '✓  ' : '    ') + option.label, () => {
        box.close()
        if (!el.isConnected || option.closest('select') !== el || option.matches(':disabled') || option.selected) return
        el.selectedIndex = option.index
        el.dispatchEvent(new Event('input', {bubbles:true, composed:true}))
        el.dispatchEvent(new Event('change', {bubbles:true}))
      })
      b.dataset.index = option.index
      b.disabled = option.matches(':disabled')
      if (b.disabled) b.style.opacity = '0.4'
      if (option.selected) { b.style.background = '#215665'; b.autofocus = true }
    }
    box.onclose = () => { box.remove(); if (el.isConnected) el.focus({preventScroll:true}) }
    box.onkeydown = event => {
      if (!['ArrowUp','ArrowDown'].includes(event.key)) return
      event.preventDefault()
      event.stopPropagation()
      const buttons = [...box.querySelectorAll('button:enabled')]
      buttons.at((buttons.indexOf(document.activeElement)+(event.key==='ArrowDown'?1:-1)) % buttons.length)?.focus()
    }
    document.body.append(box)
    box.showModal()
  }, true)
  if (window !== window.top) return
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
  // The headless browser has no visible download shelf. Retain blob exports
  // before their URL is revoked. Fetch server files only after confirmation.
  let download
  window.addEventListener('click', e => {
    const a = e.target.closest?.('a[download]')
    if (!a || e.defaultPrevented) return
    e.preventDefault()
    if (download) return
    const url = new URL(a.href)
    if (url.origin !== origin || (url.protocol !== 'blob:' && !['http:', 'https:'].includes(url.protocol))) return
    const get = () => request(url.href, {redirect:'error',signal:AbortSignal.timeout(30000)})
    const held = url.protocol === 'blob:' ? get().catch(() => null) : null
    const name = a.download || url.pathname.split('/').pop() || '附件'
    download = {id:crypto.randomUUID(),name,get,held}
  }, true)
  window.jhDownload = async (id, save) => {
    const item = download
    if (!item || item.id !== id) return null
    download = null
    if (!save) return null
    const response = await (item.held || item.get())
    const limit = 20 * 1024 * 1024
    if (!response?.ok || Number(response.headers.get('content-length')) > limit) return null
    const reader = response.body.getReader()
    const chunks = []
    let size = 0
    while (true) {
      const {done,value} = await reader.read()
      if (done) break
      size += value.length
      if (size > limit) { await reader.cancel(); return null }
      chunks.push(value)
    }
    return new Promise((resolve,reject) => {
      const r = new FileReader()
      r.onload = () => resolve({data:r.result.split(',')[1]})
      r.onerror = reject
      r.readAsDataURL(new Blob(chunks))
    })
  }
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
    return {download:download && {id:download.id,name:download.name}, favorite, picker: !!picker?.isConnected, mask: localStorage.getItem('blur') === 'all',
      guide: !!localStorage.getItem('guideDone'), blocked, group: Number(location.pathname.match(/^\/chat\/(\d+)/)?.[1] || 0)}
  }
  window.jhChoose = dt => {
    const el = picker
    if (!dt) { picker = null; return false }
    if (!el?.isConnected || !dt.files.length || (!el.multiple && dt.files.length > 1)) return false
    picker = null
    el.files = dt.files
    el.dispatchEvent(new Event('change', {bubbles: true}))
    return true
  }
})
