// This runs in a fresh about:blank tab. It has no site cookies or file access.
async (encoded, type) => {
  const blob = new Blob([Uint8Array.from(atob(encoded), c => c.charCodeAt(0))], {type})
  const video = document.createElement('video')
  video.muted = true
  video.playsInline = true
  document.body.append(video)
  await new Promise((resolve, reject) => {
    video.onloadeddata = resolve
    video.onerror = () => reject(Error('unsupported video'))
    video.src = URL.createObjectURL(blob)
  })
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  const w = video.videoWidth, h = video.videoHeight
  if (!w || !h) throw Error('no video track')
  window.sampleClip = async (playing, muted, delta, width, height, replay) => {
    video.muted = muted
    if (delta || (video.ended && replay)) {
      const end = Number.isFinite(video.duration) ? Math.max(0,video.duration-.05) : video.currentTime+5
      const position = delta ? Math.max(0,Math.min(end,video.currentTime+delta)) : 0
      if (position !== video.currentTime) await new Promise((resolve,reject) => {
        video.onseeked = resolve
        video.onerror = reject
        video.currentTime = position
      })
    }
    if (playing && video.paused && !video.ended) await video.play()
    if (!playing) video.pause()
    const scale = Math.min(1,width/w,height/h)
    canvas.width = Math.max(1,Math.round(w*scale))
    canvas.height = Math.max(1,Math.round(h*scale))
    ctx.drawImage(video,0,0,canvas.width,canvas.height)
    return {w,h,time:video.currentTime,duration:Number.isFinite(video.duration)?video.duration:0,
      ended:video.ended,frame:canvas.toDataURL('image/jpeg',.9).split(',')[1]}
  }
  return true
}
