// Loaded only by the disposable site. No AI requests leave this process.
globalThis.fetch = async (input, init) => {
  const url = new URL(input.url ?? input)
  if (url.hostname === 'cdn.syndication.twimg.com' && url.searchParams.get('id') === '123456789') {
    return Response.json({id_str:'123456789',text:'山间的日落与小船',user:{name:'摄影分享'},mediaDetails:[{type:'photo',media_url_https:'https://pbs.twimg.com/media/fixture.png'}]})
  }
  if (url.href === 'https://pbs.twimg.com/media/fixture.png') {
    const {readFileSync}=await import('node:fs')
    return new Response(readFileSync(new URL('../assets/dusk.png',import.meta.url)),{headers:{'Content-Type':'image/png'}})
  }
  if (url.hostname !== 'guess-fixture.invalid') throw Error('Offline fixture')
  const content = JSON.stringify({reference:'苹果是一种果树的果实，常见红色和绿色，果肉清脆，可以直接食用。'})
  return Response.json({choices:[{message:{role:'assistant',content},finish_reason:'stop'}],usage:{prompt_tokens:30,completion_tokens:25,total_tokens:55}})
}
