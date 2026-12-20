import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { JSDOM } from 'jsdom'
import { build } from 'vite'

// Run the actual React entry and bridge, with no native calls, network or persistent state.
const [bundle] = await build({
  configFile: false,
  define: { 'process.env.NODE_ENV': '"production"' },
  logLevel: 'error',
  esbuild: { jsx: 'automatic' },
  build: {
    write: false,
    lib: { entry: 'src/main.tsx', formats: ['iife'], name: 'ElevenBoxTest' },
  },
})
const source = bundle.output.find(item => item.type === 'chunk').code

async function until(condition, description) {
  for (let tries = 0; tries < 100; tries++) {
    if (condition()) return
    await delay(10)
  }
  assert.fail(description)
}

async function mount(t, overrides = {}, ready = '一键总览') {
  const { window } = new JSDOM('<div id="root"></div>', { runScripts: 'outside-only' })
  t.after(() => window.close())
  const doc = window.document
  const find = selector => doc.querySelector(selector)
  const text = () => doc.body.textContent
  const button = label => [...doc.querySelectorAll('button')].find(el => el.textContent.trim() === label)
  const click = async label => {
    await until(() => button(label) && !button(label).disabled, '未找到按钮 ' + label)
    button(label).click()
    await delay(15)
  }
  const enter = (field, value) => {
    const setter = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), 'value').set
    setter.call(field, value)
    field.dispatchEvent(new window.Event('input', { bubbles: true }))
  }
  const state = {
    selectedNodeId: 'a', nodes: [{ id: 'a', name: 'node', protocol: 'ss', subscriptionId: '1', port: 80 }],
    subscriptions: ['1', '2'].map(id => ({ id, name: 'group' + id, url: 'https://sub.test/' + id + '?token=PRIVATE', updatedAt: '2026-01-01' })),
    settings: { theme: 'light', mixedPort: 7890, clashApiPort: 9090, allowLan: true, corePath: '', logLevel: 'info' },
    routing: { mode: 'rule', customRules: [] }, trafficHistory: [],
  }
  const runtime = { connected: true, healthStatus: 'healthy', activeNodeId: 'a', activeNodeName: 'node', uptimeSeconds: 10 }
  const app = {
    GetState: async () => structuredClone(state),
    GetDataDirInfo: async () => ({ currentDir: 'old', defaultDir: 'default', isCustom: true }),
    GetAppVersion: async () => 'vTest',
    GetLocalLANIP: async () => '192.168.1.10',
    GetUpdateProgress: async () => ({ status: 'idle' }),
    GetRuntimeStatus: async () => ({ ...runtime }),
    GetTrafficHistory: async () => [],
    GetLogs: async () => [],
    GetConnections: async () => [],
    BrowseDataDir: async () => 'new',
    ...overrides,
  }
  window.go = { main: { App: app } }
  window.confirm = () => true
  window.structuredClone = structuredClone
  // No periodic refresh can mask missing explicit refreshes after mutations.
  const schedule = window.setTimeout.bind(window)
  window.setTimeout = (fn, ms, ...args) => ms >= 1000 ? 0 : schedule(fn, ms, ...args)
  window.eval(source)
  await until(() => text().includes(ready), '未加载 ' + ready)
  return { app, state, runtime, find, text, button, click, enter, doc, window }
}

for (const reset of [false, true]) {
  test((reset ? '恢复默认' : '切换目录') + '默认不迁移，提交后显示重连警告并主动重读连接状态', async t => {
    const ui = await mount(t)
    await ui.click('安全与设置')
    await ui.click(reset ? '恢复默认' : '切换目录')
    assert.equal(ui.find('.fixed input[type=checkbox]').checked, false)
    let args
    ui.app[reset ? 'ResetDefaultDataDir' : 'SwitchDataDir'] = async (...input) => {
      args = input
      ui.runtime.connected = false
      return { success: true, message: '已切换目录，自动重连失败' }
    }
    await ui.click('确认切换目录')
    assert.deepEqual(args, reset ? [false] : ['new', false])
    await until(() => ui.text().includes('自动重连失败') && ui.text().includes('未连接'), '需要明确警告和断开状态')
    assert.doesNotMatch(ui.text(), /重连成功/)
    assert.equal(ui.button('确认切换目录'), undefined)
  })
}

test('迁移需额外确认，拒绝覆盖或 success:false 时保留对话框', async t => {
  const ui = await mount(t)
  await ui.click('安全与设置')
  await ui.click('切换目录')
  ui.find('.fixed input').click()
  await delay(10)
  assert.equal(ui.button('确认切换目录').disabled, true)
  ui.doc.querySelectorAll('.fixed input')[1].click()
  ui.app.SwitchDataDir = async () => { throw Error('目标已存在') }
  await ui.click('确认切换目录')
  assert.match(ui.text(), /目标已存在/)
  ui.app.SwitchDataDir = async () => ({ success: false, message: '目录不可写' })
  await ui.click('确认切换目录')
  assert.ok(ui.button('确认切换目录'))
  assert.match(ui.text(), /目录不可写/)
})

test('优先详细刷新，失败不重试旧接口，仅缺少方法时兼容数字', async t => {
  const ui = await mount(t)
  let calls = 0
  ui.app.RefreshAllSubscriptions = async () => { calls++; return 3 }
  ui.app.RefreshAllSubscriptionsDetailed = async () => ({ count: 4, failures: ['group2 超时'] })
  await ui.click('节点与订阅')
  await ui.click('刷新全部订阅')
  assert.match(ui.text(), /group2 超时/)
  assert.match(ui.text(), /4 个节点/)
  ui.app.RefreshAllSubscriptionsDetailed = async () => { throw Error('批量失败') }
  await ui.click('刷新全部订阅')
  assert.equal(calls, 0)
  assert.match(ui.text(), /批量失败/)
  delete ui.app.RefreshAllSubscriptionsDetailed
  await ui.click('刷新全部订阅')
  assert.equal(calls, 1)
  assert.match(ui.text(), /3 个节点，各组结果请查看诊断日志/)
  assert.doesNotMatch(ui.text(), /全部远程订阅已刷新|group2 超时/)
})

test('导入拒绝保留多行草稿与备注，成功才清空，默认隐藏订阅 URL', async t => {
  const ui = await mount(t)
  await ui.click('节点与订阅')
  const textarea = ui.find('textarea')
  const name = ui.find('input[placeholder^="分组备注"]')
  ui.enter(name, 'mygroup')
  ui.enter(textarea, 'ss://one\nss://two')
  ui.app.ImportContent = async () => { throw Error('失败 https://sub.test/?token=PRIVATE') }
  await ui.click('导入')
  assert.equal(name.value, 'mygroup')
  assert.equal(textarea.value, 'ss://one\nss://two')
  ui.app.ImportContent = async () => 2
  await ui.click('导入')
  assert.equal(textarea.value, '')
  ui.find('button[aria-pressed]').click()
  await until(() => ui.find('[title="复制订阅链接"]'), '未选择分组')
  assert.doesNotMatch(ui.doc.body.innerHTML, /PRIVATE/)
})

test('设置串行合并，端口草稿校验后仅提交一次', async t => {
  const ui = await mount(t)
  await ui.click('安全与设置')
  const writes = []
  ui.app.UpdateSettings = async s => {
    await delay(35)
    writes.push(s)
    ui.state.settings = s
  }
  const toggle = text => [...ui.doc.querySelectorAll('label')].find(el => el.textContent.includes(text)).querySelector('input')
  toggle('允许局域网共享代理').click()
  toggle('启动时自动检查更新').click()
  await until(() => writes.length === 2, '缺少写入')
  assert.equal(writes[1].allowLan, false)
  assert.equal(writes[1].autoCheckUpdate, true)
  const port = ui.find('input[type=number]')
  for (const bad of ['', '65536', '9090', '1.5']) {
    ui.enter(port, bad)
    await ui.click('应用端口与内核路径')
    assert.ok(ui.find('[role="alert"]'))
    assert.equal(writes.length, 2)
  }
  ui.enter(port, '7891')
  assert.equal(writes.length, 2)
  await ui.click('应用端口与内核路径')
  await until(() => writes.length === 3, '端口未提交')
  assert.equal(writes[2].mixedPort, 7891)
  assert.equal(writes[2].logLevel, 'info')
})

test('旧状态不猜端口和健康，新状态显示实际端口、内核及遥测错误', async t => {
  const ui = await mount(t)
  assert.doesNotMatch(ui.text(), /网络健康|系统代理接管中/)
  await ui.click('安全与设置')
  assert.equal(ui.button('复制地址').disabled, true)
  Object.assign(ui.runtime, { activeMixedPort: 7895, activeCorePath: 'helper.exe', viaHelper: true, telemetryError: '监控离线' })
  await ui.click('实时诊断')
  assert.match(ui.text(), /连接数据不可用：监控离线/)
  await ui.click('安全与设置')
  assert.match(ui.text(), /192.168.1.10:7895/)
  assert.match(ui.text(), /helper.exe/)
  assert.equal(ui.button('复制地址').disabled, false)
})

test('启动主数据可重试，附属信息失败不阻塞', async t => {
  const ui = await mount(t, {
    GetState: async () => { throw Error('无法访问') },
    GetLocalLANIP: async () => { throw Error('网络不可用') },
  }, '重试')
  ui.app.GetState = async () => ui.state
  await ui.click('重试')
  assert.ok(ui.button('节点与订阅'))
})

test('配置预览遮盖多节点凭据，无法解析时不回显原文', async t => {
  const ui = await mount(t)
  await ui.click('可视化分流')
  ui.app.ExportSingBoxPreview = async () => JSON.stringify({
    outbounds: [{ password: 'PRIVATE' }, { uuid: 'PRIVATE', transport: { headers: { key: 'PRIVATE' }, paths: [{ path: '/PRIVATE' }] }, nested: [{ endpoint: 'https://user:PRIVATE@example.test/x?key=PRIVATE', public_key: 'PRIVATE' }] }],
    experimental: { clash_api: { secret: 'PRIVATE' } },
  })
  await ui.click('预览编译配置')
  assert.match(ui.text(), /outbounds/)
  assert.doesNotMatch(ui.text(), /PRIVATE/)
  await ui.click('复制预览')
  assert.match(ui.text(), /请选中预览中的文本手动复制/)
  let copied
  Object.defineProperty(ui.window.navigator, 'clipboard', { value: { writeText: async value => { copied = value } } })
  await ui.click('复制预览')
  assert.equal(copied, ui.find('pre').textContent)
  assert.doesNotMatch(copied, /PRIVATE/)
  ui.find('pre').parentElement.querySelector('button').click()
  ui.app.ExportSingBoxPreview = async () => 'PRIVATE'
  await ui.click('预览编译配置')
  assert.doesNotMatch(ui.text(), /PRIVATE/)
  assert.match(ui.text(), /无法生成安全预览/)
})

test('批量刷新区分无链接、零更新、诊断和 null', async t => {
  const ui = await mount(t)
  let calls = 0
  let result = { count: 0, failures: ['当前没有可刷新的远程订阅链接'] }
  ui.app.RefreshAllSubscriptionsDetailed = async () => { calls++; return result }
  await ui.click('节点与订阅')
  await ui.click('刷新全部订阅')
  assert.match(ui.text(), /本次未更新节点/)
  assert.doesNotMatch(ui.text(), /组失败|批量刷新诊断/)
  result = { count: 0, failures: ['刷新订阅「group1」失败: 超时', '刷新订阅「group2」失败: https://sub.test/?token=PRIVATE'] }
  await ui.click('刷新全部订阅')
  assert.match(ui.text(), /group1.*group2/)
  assert.doesNotMatch(ui.text(), /组失败|PRIVATE/)
  let retries = 0
  ui.app.RefreshSubscription = async id => { assert.equal(id, '2'); retries++; return 2 }
  const retry = [...ui.doc.querySelectorAll('button[title]')].filter(button => button.title === '刷新「group2」分组的订阅节点')
  assert.equal(retry.length, 1)
  retry[0].click()
  await until(() => retries === 1, '没有单组重试')
  result = { count: 8, failures: null }
  await ui.click('刷新全部订阅')
  assert.match(ui.text(), /更新了 8 个节点/)
  assert.doesNotMatch(ui.text(), /批量刷新诊断/)
  assert.equal(calls, 3)
  ui.state.subscriptions = []
  await ui.click('刷新全部订阅')
  assert.match(ui.text(), /当前没有可刷新的远程订阅链接/)
  assert.equal(ui.button('刷新全部订阅'), undefined)
  assert.equal(calls, 3)
})

test('分流拒绝非法网段，保存 IPv4 和 IPv6，估算失败丢弃旧结果', async t => {
  const ui = await mount(t)
  await ui.click('可视化分流')
  ui.app.UpdateRouting = async routing => { ui.state.routing = routing }
  const type = [...ui.doc.querySelectorAll('select')].find(select => [...select.options].some(o => o.value === 'ip_cidr'))
  type.value = 'ip_cidr'
  type.dispatchEvent(new ui.window.Event('change', { bubbles: true }))
  await delay(15)
  const field = type.closest('form').querySelector('input')
  for (const bad of ['192.168.1.256/24', '10.0.0.1/33', '::1/129']) {
    ui.enter(field, bad)
    await ui.click('添加')
    assert.match(ui.text(), /请输入有效的 IPv4 或 IPv6/)
    assert.equal(ui.state.routing.customRules.length, 0)
  }
  for (const value of ['10.0.0.0/24', '2001:db8::/32']) {
    ui.enter(field, value)
    await ui.click('添加')
    assert.equal(ui.state.routing.customRules[0].value, value)
  }
  await ui.click('一键总览')
  await ui.click('可视化分流')
  assert.match(ui.text(), /2001:db8::\/32/)
  assert.match(ui.text(), /10.0.0.0\/24/)
  ui.app.TestDomainRoute = async () => ({ action: 'proxy', domain: 'example.test', reason: '旧结果' })
  ui.enter(ui.find('input[placeholder^="测试任意网站"]'), 'example.test')
  await ui.click('估算域名走向')
  assert.match(ui.text(), /旧结果/)
  ui.app.TestDomainRoute = async () => { throw Error('估算失败') }
  await ui.click('估算域名走向')
  assert.match(ui.text(), /无法判断/)
  assert.doesNotMatch(ui.text(), /旧结果/)
})

test('监控区分空列表和读取错误，流量和更新进度失败可见', async t => {
  const ui = await mount(t, {
    GetUpdateProgress: async () => { throw Error('读取更新失败') },
  })
  await ui.click('实时诊断')
  assert.match(ui.text(), /暂无连接数据/)
  ui.app.GetConnections = async () => { throw Error('遥测请求失败') }
  await ui.click('一键总览')
  await ui.click('实时诊断')
  assert.match(ui.text(), /遥测请求失败/)
  assert.doesNotMatch(ui.text(), /暂无连接数据/)
  ui.app.GetTrafficHistory = async () => { throw Error('流量统计读取失败') }
  await ui.click('一键总览')
  await until(() => ui.text().includes('无法刷新流量统计'), '流量刷新错误不可见')
  await ui.click('安全与设置')
  assert.match(ui.text(), /无法读取更新进度/)
})


test('取消删除及在用节点保护都阻止整组删除', async t => {
  const ui = await mount(t)
  let deletes = 0
  ui.app.DeleteSubscription = async () => { deletes++ }
  await ui.click('节点与订阅')
  const group = [...ui.doc.querySelectorAll('button[aria-pressed]')].find(button => button.textContent.includes('group1'))
  assert.ok(group)
  group.click()
  ui.window.confirm = () => false
  await ui.click('删除整组')
  assert.equal(deletes, 0)
  ui.window.confirm = () => true
  await ui.click('删除整组')
  assert.equal(deletes, 0)
  assert.match(ui.text(), /删除正在使用的节点/)
})

test('设置写入失败后队列继续，后续变更保留', async t => {
  const ui = await mount(t)
  const writes = []
  ui.app.UpdateSettings = async settings => {
    writes.push(settings)
    if (writes.length === 1) {
      await delay(35)
      throw Error('写入失败')
    }
    ui.state.settings = settings
  }
  await ui.click('安全与设置')
  const toggle = text => [...ui.doc.querySelectorAll('label')].find(el => el.textContent.includes(text)).querySelector('input')
  toggle('允许局域网共享代理').click()
  toggle('启动时自动检查更新').click()
  await until(() => writes.length === 2, '失败阻塞了后续写入')
  await ui.click('一键总览')
  await ui.click('安全与设置')
  assert.equal(toggle('允许局域网共享代理').checked, true)
  assert.equal(toggle('启动时自动检查更新').checked, true)
})

test('03 保存后忽略先发起、后返回的旧配置', async t => {
  const ui = await mount(t)
  const stale = structuredClone(ui.state)
  let resolveOld
  let holdNextRead = true
  ui.app.GetState = async () => {
    if (!holdNextRead) return structuredClone(ui.state)
    holdNextRead = false
    return new Promise(resolve => { resolveOld = resolve })
  }
  let writes = 0
  ui.app.UpdateSettings = async settings => { writes++; ui.state.settings = settings }
  await ui.click('安全与设置')
  await until(() => resolveOld, '没有捕获旧配置请求')
  const label = [...ui.doc.querySelectorAll('label')].find(el => el.textContent.includes('允许局域网共享代理'))
  const toggle = label.querySelector('input')
  toggle.click()
  await until(() => writes === 1 && !toggle.checked, '新值未保存')
  resolveOld(stale)
  await delay(25)
  assert.equal(toggle.checked, false)
  assert.equal(ui.state.settings.allowLan, false)
  assert.equal(writes, 1)
})

test('04 连接中取消服务操作时不调用桌面接口', async t => {
  const ui = await mount(t)
  Object.defineProperty(ui.window.navigator, 'platform', { value: 'Win32' })
  const actions = []
  ui.app.InstallTunHelper = async () => { actions.push('install') }
  ui.app.UninstallTunHelper = async () => { actions.push('uninstall') }
  ui.app.RelaunchAsAdmin = async () => { actions.push('relaunch') }
  const prompts = []
  ui.window.confirm = message => { prompts.push(message); return false }
  await ui.click('安全与设置')
  await ui.click('一键安装服务')
  await ui.click('以管理员重启（备用）')
  ui.runtime.helperInstalled = true
  await ui.click('一键总览')
  await ui.click('安全与设置')
  await ui.click('修复/重装服务')
  await ui.click('卸载服务')
  assert.equal(prompts.length, 4)
  assert.ok(prompts.every(message => message.includes('断开当前连接')))
  assert.deepEqual(actions, [])
  assert.match(ui.text(), /已连接/)
})

test('05 重复订阅链接保留编辑，单节点删除须确认且保护在用节点', async t => {
  const ui = await mount(t)
  let updates = 0
  const deleted = []
  ui.app.UpdateSubscription = async () => { updates++ }
  ui.app.DeleteNode = async id => {
    deleted.push(id)
    ui.state.nodes = ui.state.nodes.filter(node => node.id !== id)
  }
  await ui.click('节点与订阅')
  ui.find('button[title^="编辑「group1」"]').click()
  await until(() => ui.find('input[placeholder^="https://... 远程订阅地址"]'), '未打开编辑')
  const url = ui.find('input[placeholder^="https://... 远程订阅地址"]')
  ui.enter(url, ui.state.subscriptions[1].url)
  await ui.click('保存')
  assert.match(ui.text(), /该订阅链接已用于其他分组/)
  assert.equal(updates, 0)
  assert.equal(url.value, ui.state.subscriptions[1].url)
  await ui.click('取消')
  const remove = () => ui.find('button[title="删除节点"]').click()
  ui.window.confirm = () => false
  remove()
  await delay(20)
  assert.deepEqual(deleted, [])
  ui.window.confirm = () => true
  remove()
  await until(() => ui.text().includes('删除正在使用的节点'), '未提示在用节点保护')
  assert.deepEqual(deleted, [])
  ui.runtime.connected = false
  remove()
  await until(() => ui.state.nodes.length === 0 && !ui.find('button[title="删除节点"]'), '未刷新删除结果')
  assert.deepEqual(deleted, ['a'])
})

test('07 取消规则删除零写入，确认后保存且重开仍已删除', async t => {
  const ui = await mount(t)
  const rule = { id: 'test', enabled: true, matchType: 'ip_cidr', action: 'direct', value: '10.1.0.0/16' }
  ui.state.routing.customRules = [rule]
  let writes = 0
  ui.app.UpdateRouting = async routing => { writes++; ui.state.routing = routing }
  await ui.click('可视化分流')
  await until(() => ui.text().includes(rule.value), '未渲染测试规则')
  const row = [...ui.doc.querySelectorAll('span')].find(el => el.textContent === rule.value).parentElement.parentElement
  const remove = row.querySelector('button')
  ui.window.confirm = () => false
  remove.click()
  await delay(20)
  assert.equal(writes, 0)
  assert.match(ui.text(), /10\.1\.0\.0\/16/)
  ui.window.confirm = () => true
  remove.click()
  await until(() => writes === 1 && !ui.text().includes(rule.value), '未保存删除')
  await ui.click('一键总览')
  await ui.click('可视化分流')
  assert.deepEqual(ui.state.routing.customRules, [])
  assert.doesNotMatch(ui.text(), /10\.1\.0\.0\/16/)
})

test('08 展示正常连接，清空流量失败时保留统计与确认框', async t => {
  const date = new Date()
  const day = [date.getFullYear(), String(date.getMonth() + 1).padStart(2, '0'), String(date.getDate()).padStart(2, '0')].join('-')
  const row = { id: 'test-connection', host: 'fixture.example.test', destination: '192.0.2.1:443', network: 'tcp', rule: 'test-rule', chain: 'direct', download: 4096, upload: 2048, start: new Date().toISOString() }
  let resets = 0
  const ui = await mount(t, {
    GetConnections: async () => [row],
    GetTrafficHistory: async () => [{ date: day, download: 5242880, upload: 1048576, byGroup: {} }],
    ResetTrafficHistory: async () => { resets++; throw Error('模拟流量存储写入失败') },
  })
  await ui.click('实时诊断')
  assert.match(ui.text(), /fixture\.example\.test.*tcp.*test-rule/)
  assert.doesNotMatch(ui.text(), /暂无连接数据|连接数据不可用/)
  await ui.click('一键总览')
  await ui.click('清空全部')
  const before = ui.text().match(/\d+(?:\.\d+)? MB/g)
  assert.ok(before?.length, '未显示原有流量')
  await ui.click('确认清空全部')
  assert.equal(resets, 1)
  assert.match(ui.text(), /模拟流量存储写入失败/)
  assert.ok(ui.button('确认清空全部'))
  assert.deepEqual(ui.text().match(/\d+(?:\.\d+)? MB/g), before)
  assert.doesNotMatch(ui.text(), /历史流量统计已清空/)
})
