import assert from 'node:assert/strict'

export async function testNotifications(server) {
  const { notificationClient, changed } = await server.ssrLoadModule('/src/notifications.ts')
  const controller = new AbortController()
  const sdk = notificationClient('stock','v1',controller.signal)
  const { fetch, location } = globalThis
  const requests = []
  let updates = 0
  const refresh = () => updates++
  changed.addEventListener('refresh',refresh)
  try {
    globalThis.location = { origin: 'http://localhost' }
    globalThis.fetch = async (path,options) => {
      requests.push([path,options.method,JSON.parse(options.body)])
      return new Response(null,{status:204})
    }
    await assert.rejects(sdk.notification({title:'Invalid',at:'invalid'}))
    assert.equal(sdk.used,false)
    const notice = {title:'Test', key:'repeat', roles:['admin'], at:'2028-01-02T10:00:00+03:00',
      actions:[{label:'Details',href:'#sales/list'}]}
    await sdk.notification(notice)
    assert.deepEqual(requests[0],['/workspace/plugins/stock/v1/notifications','POST',
      {...notice,at:'2028-01-02T07:00:00.000Z'}])
    controller.abort()
    await assert.rejects(sdk.notification(notice))
    assert.equal(requests.length,1)
    assert.equal(updates,1)
  } finally {
    changed.removeEventListener('refresh',refresh)
    Object.assign(globalThis,{fetch,location})
  }
}
