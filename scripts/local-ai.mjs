// Loaded only by the disposable site. No AI requests leave this process.
globalThis.fetch = async (input, init) => {
  const url = new URL(input.url ?? input)
  if (url.hostname !== 'guess-fixture.invalid') throw Error('Offline fixture')
  const content = JSON.stringify({reference:'苹果是一种果树的果实，常见红色和绿色，果肉清脆，可以直接食用。'})
  return Response.json({choices:[{message:{role:'assistant',content},finish_reason:'stop'}],usage:{prompt_tokens:30,completion_tokens:25,total_tokens:55}})
}
