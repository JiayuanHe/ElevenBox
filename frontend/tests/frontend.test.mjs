import assert from 'node:assert/strict'
import { test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { readFileSync } from 'node:fs'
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
  const listeners = new Map()
  window.runtime = { EventsOn: (name, fn) => {
    const set = listeners.get(name) || new Set()
    listeners.set(name, set)
    set.add(fn)
    return () => set.delete(fn)
  } }
  window.fire = (name, payload) => listeners.get(name)?.forEach(fn => fn(payload))
  window.confirm = () => true
  window.structuredClone = structuredClone
  // No periodic refresh can mask missing explicit refreshes after mutations.
  const schedule = window.setTimeout.bind(window)
  window.setTimeout = (fn, ms, ...args) => {
    if (ms === 1000) window.tick = fn
    return ms >= 1000 ? 0 : schedule(fn, ms, ...args)
  }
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
  await ui.click('刷新全部')
  assert.match(ui.text(), /group2 超时/)
  assert.match(ui.text(), /4 个节点/)
  ui.app.RefreshAllSubscriptionsDetailed = async () => { throw Error('批量失败') }
  await ui.click('刷新全部')
  assert.equal(calls, 0)
  assert.match(ui.text(), /批量失败/)
  delete ui.app.RefreshAllSubscriptionsDetailed
  await ui.click('刷新全部')
  assert.equal(calls, 1)
  assert.match(ui.text(), /3 个节点，各组结果请查看诊断日志/)
  assert.doesNotMatch(ui.text(), /全部远程订阅已刷新|group2 超时/)
})

test('导入拒绝保留多行草稿与备注，成功才清空，默认隐藏订阅 URL', async t => {
  const ui = await mount(t)
  await ui.click('节点与订阅')
  await ui.click('+ 导入订阅')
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
  ui.find('main button[aria-pressed]').click()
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
  await ui.click('刷新全部')
  assert.match(ui.text(), /本次未更新节点/)
  assert.doesNotMatch(ui.text(), /组失败|批量刷新诊断/)
  result = { count: 0, failures: ['刷新订阅「group1」失败: 超时', '刷新订阅「group2」失败: https://sub.test/?token=PRIVATE'] }
  await ui.click('刷新全部')
  assert.match(ui.text(), /group1.*group2/)
  assert.doesNotMatch(ui.text(), /组失败|PRIVATE/)
  let retries = 0
  ui.app.RefreshSubscription = async id => { assert.equal(id, '2'); retries++; return 2 }
  const group2 = [...ui.doc.querySelectorAll('button[aria-pressed]')].find(button => button.textContent.includes('group2'))
  assert.ok(group2, '缺少 group2 分组胶囊')
  group2.click()
  await until(() => ui.find('button[title="更新「group2」分组的订阅节点"]'), '未显示分组更新订阅')
  ui.find('button[title="更新「group2」分组的订阅节点"]').click()
  await until(() => retries === 1, '没有单组重试')
  result = { count: 8, failures: null }
  await ui.click('刷新全部')
  assert.match(ui.text(), /更新了 8 个节点/)
  assert.doesNotMatch(ui.text(), /批量刷新诊断/)
  assert.equal(calls, 3)
  ui.state.subscriptions = []
  await ui.click('刷新全部')
  assert.match(ui.text(), /当前没有可刷新的远程订阅链接/)
  assert.equal(ui.button('刷新全部'), undefined)
  assert.equal(calls, 3)
})

test('分流拒绝非法网段，保存 IPv4 和 IPv6，估算失败丢弃旧结果', async t => {
  const ui = await mount(t)
  await ui.click('可视化分流')
  ui.app.UpdateRouting = async routing => { ui.state.routing = routing }
  await ui.click('+ 添加自定义规则')
  const openType = () => {
    const type = [...ui.doc.querySelectorAll('select')].find(select => [...select.options].some(o => o.value === 'ip_cidr'))
    type.value = 'ip_cidr'
    type.dispatchEvent(new ui.window.Event('change', { bubbles: true }))
    return type
  }
  let type = openType()
  await delay(15)
  let field = type.closest('form').querySelector('input')
  for (const bad of ['192.168.1.256/24', '10.0.0.1/33', '::1/129']) {
    ui.enter(field, bad)
    await ui.click('添加')
    assert.match(ui.text(), /请输入有效的 IPv4 或 IPv6/)
    assert.equal(ui.state.routing.customRules.length, 0)
  }
  for (const value of ['10.0.0.0/24', '2001:db8::/32']) {
    if (!ui.button('添加')) {
      await ui.click('+ 添加自定义规则')
      type = openType()
      await delay(15)
      field = type.closest('form').querySelector('input')
    }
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
  ui.window.confirm = () => { throw Error('WKWebView 不支持 confirm') }
  await ui.click('删除整组')
  assert.match(ui.find('[role="alertdialog"]').textContent, /group1.*1 个节点/)
  await ui.click('取消')
  assert.equal(deletes, 0)
  await ui.click('删除整组')
  await ui.click('确认删除')
  assert.equal(deletes, 0)
  assert.match(ui.text(), /删除正在使用的节点/)
})

test('分组删除失败有提示，重试成功后刷新分组和节点', async t => {
  const ui = await mount(t)
  ui.runtime.connected = false
  ui.window.confirm = () => false
  await ui.click('节点与订阅')
  const group = () => [...ui.doc.querySelectorAll('button[aria-pressed]')].find(b => b.textContent.includes('group1'))
  group().click()
  ui.app.DeleteSubscription = async () => { throw Error('写入配置失败') }
  await ui.click('删除整组')
  await ui.click('确认删除')
  assert.match(ui.text(), /写入配置失败/)
  assert.ok(group())
  const calls = []
  ui.app.DeleteSubscription = async id => {
    calls.push(id)
    ui.state.subscriptions = ui.state.subscriptions.filter(sub => sub.id !== id)
    ui.state.nodes = []
  }
  await ui.click('删除整组')
  await ui.click('确认删除')
  assert.deepEqual(calls, ['1'])
  assert.equal(group(), undefined)
  assert.match(ui.text(), /已删除该分组及其节点/)
})

test('未连接时选择 TUN 只提示连接后生效', async t => {
  const ui = await mount(t, {
    GetRuntimeStatus: async () => ({ connected: false, canUseTun: true, tunActive: false }),
    SetProxyTakeoverMode: async () => {},
  })
  await ui.click('TUN 全局')
  assert.match(ui.text(), /已选择 TUN 模式，连接后生效/)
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
  const cancelPrompt = async () => {
    await until(() => ui.find('[role="alertdialog"]'), '未显示服务操作确认')
    prompts.push(ui.find('[role="alertdialog"]').textContent)
    await ui.click('取消')
  }
  await ui.click('安全与设置')
  const helperRow = () => [...ui.doc.querySelectorAll('.eb-set-row')].find(el => el.textContent.includes('后台免密授权服务'))
  await until(() => helperRow()?.querySelector('button'), '未找到后台免密授权服务')
  helperRow().querySelector('button').click()
  await cancelPrompt()
  await ui.click('以管理员重启（备用）')
  await cancelPrompt()
  ui.runtime.helperInstalled = true
  await ui.click('一键总览')
  await ui.click('安全与设置')
  await ui.click('修复重装')
  await cancelPrompt()
  await ui.click('卸载')
  await cancelPrompt()
  assert.equal(prompts.length, 4)
  assert.ok(prompts.slice(0, 3).every(message => message.includes('断开当前连接')))
  assert.match(prompts[3], /卸载后台免密授权服务/)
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
  const group1 = [...ui.doc.querySelectorAll('button[aria-pressed]')].find(button => button.textContent.includes('group1'))
  assert.ok(group1, '缺少 group1 分组胶囊')
  group1.click()
  await until(() => ui.button('编辑'), '未显示分组编辑')
  await ui.click('编辑')
  await until(() => ui.find('input[placeholder^="https://... 远程订阅地址"]'), '未打开编辑')
  const url = ui.find('input[placeholder^="https://... 远程订阅地址"]')
  ui.enter(url, ui.state.subscriptions[1].url)
  await ui.click('保存')
  assert.match(ui.text(), /该订阅链接已用于其他分组/)
  assert.equal(updates, 0)
  assert.equal(url.value, ui.state.subscriptions[1].url)
  await ui.click('取消')
  const remove = () => ui.find('button[title="删除节点"]').click()
  remove()
  await ui.click('取消')
  assert.deepEqual(deleted, [])
  remove()
  await ui.click('确认删除')
  await until(() => ui.text().includes('删除正在使用的节点'), '未提示在用节点保护')
  assert.deepEqual(deleted, [])
  ui.runtime.connected = false
  remove()
  await ui.click('确认删除')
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
  await ui.click('完整统计与趋势 ↗')
  await ui.click('全部流量')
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

test('M1 日志覆盖受限，悬停与手动暂停固定行，失败纠偏和 DNS 清除', async t => {
  const row = host => ({ id: host, host, destination: host, network:'TCP', rule:'rule', chain:'direct', upload:1,download:2,start:'now' })
  let dns = [{id:'dns', domain:'dns.test', time:'now', qtype:'AAAA',answers:['::1'],status:'ok'}]
  let rows = [row('old.test')]
  let failed = [{...row('failed.test'),status:'failed',failReason:'DNS 超时'}]
  let quick
  const ui = await mount(t, {
    GetConnections: async () => rows,
    GetFailedConnections: async () => ({items:failed,available:true}),
    GetDnsRecords: async () => ({items:dns,available:true}),
    QuickAddRule: async (...args) => { quick=args },
    ClearDnsRecords: async () => { dns=[] },
    ClearFailedConnections: async () => { failed=[] },
  })
  await ui.click('实时诊断')
  const list = ui.find('table').parentElement
  list.dispatchEvent(new ui.window.MouseEvent('mouseover', {bubbles:true}))
  await until(() => ui.text().includes('移开恢复'), '未暂停')
  rows=[row('new.test')]
  await ui.window.tick()
  await delay(20)
  assert.match(ui.text(),/old\.test/)
  assert.doesNotMatch(ui.text(),/new\.test/)
  list.dispatchEvent(new ui.window.MouseEvent('mouseout', {bubbles:true}))
  await until(() => ui.text().includes('new.test'), '没有合并快照')
  await ui.click('暂停采样')
  rows=[row('last.test')]
  await ui.window.tick()
  await delay(20)
  assert.match(ui.text(),/new\.test/)
  await ui.click('恢复采样')
  assert.match(ui.text(),/last\.test/)
  await ui.click('失败记录 (1)')
  await until(() => ui.text().includes('DNS 超时'), '没有日志失败原因')
  await ui.click('+ 强制代理')
  assert.deepEqual(quick,['failed.test','proxy'])
  await ui.click('清空失败记录')
  assert.equal(failed.length,0)
  await ui.click('DNS 查询 (1)')
  assert.match(ui.text(),/dns.test.*AAAA.*::1/)
  await ui.click('清空 DNS 记录')
  assert.match(ui.text(),/暂无 DNS 记录/)
})

test('M2 v0.5.1 首页隐藏当前出口且不自动探测，设置页不显示孤儿开关', async t => {
  const calls = []
  const ui = await mount(t, {
    GetRuntimeStatus: async () => ({ connected: true, activeMixedPort: 9999, activeNodeId: 'a', healthStatus: 'healthy' }),
    GetExitInfo: async force => {
      calls.push(force)
      return { status: 'ok', nodeId: 'a', viaProxy: true, countryName: '测试地区', ip: '192.0.2.7' }
    },
  })
  await delay(600)
  assert.doesNotMatch(ui.text(), /当前出口|显示 IP|刷新出口/)
  assert.equal(calls.length, 0)
  await ui.click('安全与设置')
  assert.doesNotMatch(ui.text(), /自动探测出口 IP/)
})

test('M3 首次挂载及热唤起只用脱敏摘要，队列确认与取消仅传 ID 和备注',async t=>{
  const calls=[]
  const pending=id=>({pendingId:id,maskedUrl:'https://sub.test/••••',scheme:'elevenbox',suggestedName:'group'})
  let head=pending('cold')
  const ui=await mount(t,{
    GetPendingDeepLink:async()=>head,
    ConfirmPendingDeepLink:async(...args)=>{calls.push(args);head=null;return 1},
    DismissPendingDeepLink:async id=>{calls.push(id);head=null},
  })
  await until(()=>ui.text().includes('确认导入订阅'),'冷启动未拉取')
  assert.doesNotMatch(ui.text(),/PRIVATE|token=/)
  await ui.click('取消')
  head=pending('hot')
  ui.window.fire('deeplink:pending',{pendingId:'hot'})
  await until(()=>ui.find('[aria-label="分组备注"]'),'未收到热唤起')
  ui.enter(ui.find('[aria-label="分组备注"]'),'new group')
  await ui.click('确认导入')
  assert.deepEqual(calls,['cold',['hot','new group']])
})

test('M3 测速快照恢复，乱序进度与终态后迟到事件不回退，取消等待退出',async t=>{
  let cancels=0
  const initial={taskId:'7',kind:'latency',running:true,completed:0,total:3}
  const ui=await mount(t,{GetSpeedTestState:async()=>initial,CancelSpeedTest:async()=>{cancels++}})
  await ui.click('节点与订阅')
  ui.window.fire('speedtest:progress',{...initial,completed:2,nodeId:'a',latencyMs:123})
  ui.window.fire('speedtest:progress',{...initial,completed:1,nodeId:'a',latencyMs:456})
  await until(()=>ui.text().includes('测速中 2 / 3'),'进度倒退')
  assert.match(ui.text(),/123\s*ms/)
  await ui.click('取消')
  assert.equal(cancels,1)
  assert.match(ui.text(),/取消中/)
  ui.window.fire('speedtest:done',{...initial,completed:2,cancelled:true})
  ui.window.fire('speedtest:progress',{...initial,completed:3,nodeId:'a',latencyMs:999})
  await delay(30)
  assert.doesNotMatch(ui.text(),/测速中 \d|999\s*ms/)
})

test('M1/M2 无效失败目标不能纠偏', async t => {
  const ui = await mount(t, {
    GetRuntimeStatus: async () => ({connected:true, activeMixedPort:8080, activeNodeId:'a', routingMode:'direct'}),
    GetExitInfo: async () => ({status:'idle'}),
    GetFailedConnections: async () => ({available:true, items:[{id:'unknown', host:'-', status:'failed',failReason:'失败原因未知'}]}),
  })
  assert.doesNotMatch(ui.text(), /当前出口/)
  await ui.click('实时诊断')
  await ui.click('失败记录 (1)')
  await ui.click('-')
  assert.equal(ui.button('+ 强制直连'),undefined)
  assert.equal(ui.button('+ 强制代理'),undefined)
})

test('M4 历史降级、占比、其他、排行切换与刷新错误', async t => {
  const item = label => ({key:label,label,upload:1,download:1,total:2})
  const now = new Date()
  let missing = 0
  const ui = await mount(t, {
    GetTrafficHistory: async () => [{date: [now.getFullYear(), String(now.getMonth()+1).padStart(2,'0'), '01'].join('-'), upload:10,download:0,byGroup:{}}],
    GetTrafficBreakdown: async (period,group) => ({
      hasBreakdown:period==='7d',groupId:group,isApproximate:true,
      proxyUpload:3,proxyDownload:0,directUpload:0,directDownload:1,
      unattributedUpload:missing,unattributedDownload:0,
      topApps:[item('app.exe'),item('其他')],topDomains:[item('sample.test')],topNodes:[item('Node-S')],
    }),
  })
  await ui.click('完整统计与趋势 ↗')
  await until(() => ui.text().includes('仅保存了总流量'), '缺少旧历史提示')
  await ui.click('近 7 天')
  assert.match(ui.text(), /暂无代理排行明细/)
  assert.doesNotMatch(ui.text(), /app.exe/)
  await ui.click('全部流量')
  assert.match(ui.text(),/75\.0%.*25\.0%.*近似统计.*app.exe.*其他/)
  assert.doesNotMatch(ui.text(),/未归属/)
  await ui.click('按域名')
  assert.match(ui.text(),/sample\.test/)
  await ui.click('按节点')
  assert.match(ui.text(),/Node-S/)
  missing = 1
  await ui.window.tick()
  await until(() => ui.text().includes('未归属'), '缺少未归属')
  ui.app.GetTrafficBreakdown = async () => { throw Error('failed') }
  await ui.window.tick()
  await until(() => ui.text().includes('无法读取流量去向'), '错误未显式显示')
})

test('M5 隐藏、锁屏、休眠分别暂停，全部解除后立即刷新',async t=>{
  let count=0
  const ui=await mount(t,{GetRuntimeStatus:async()=>{count++;return {connected:false}}})
  const stale=ui.window.tick
  const power=state=>ui.window.fire('system:power',{state})
  power('locked')
  power('suspended')
  ui.window.fire('system:visibility',false)
  await delay(25)
  const paused=count
  await stale()
  power('unlocked')
  power('resumed')
  await delay(25)
  assert.equal(count,paused)
  ui.window.fire('system:visibility',true)
  await until(()=>count===paused+1,'恢复未刷新')
  Object.defineProperty(ui.doc,'visibilityState',{value:'hidden',configurable:true})
  ui.doc.dispatchEvent(new ui.window.Event('visibilitychange'))
  await delay(25)
  await ui.window.tick()
  assert.equal(count,paused+1)
  Object.defineProperty(ui.doc,'visibilityState',{value:'visible',configurable:true})
  ui.doc.dispatchEvent(new ui.window.Event('visibilitychange'))
  await until(()=>count===paused+2,'可见未刷新')
})

test('M5 快捷键录制、冲突回显和清除',async t=>{
  const status={supported:true,toggleConnect:{accelerator:'Ctrl+Alt+Q',registered:true},cycleRoutingMode:{accelerator:'',registered:false}}
  const calls=[]
  const ui=await mount(t,{
    GetHotkeyStatus:async()=>status,
    UpdateHotkeys:async keys=>{
      calls.push(keys.toggleConnect)
      return {...status,toggleConnect:keys.toggleConnect?{...status.toggleConnect,error:'快捷键已被占用'}:{accelerator:'',registered:false}}
    },
  })
  await ui.click('安全与设置')
  const key=ui.find('#toggleConnect')
  key.focus()
  key.dispatchEvent(new ui.window.KeyboardEvent('keydown',{key:'e',ctrlKey:true,altKey:true,bubbles:true}))
  await until(()=>ui.text().includes('原快捷键仍然有效'),'未提示冲突')
  assert.equal(key.value,'Ctrl+Alt+Q')
  await ui.click('清除')
  assert.deepEqual(calls,['Ctrl+Alt+E',''])
  assert.equal(key.value,'未设置')
})

test('M5 完整导出明确警告、历史可选，模板不带历史',async t=>{
  const calls=[]
  const ui=await mount(t,{ExportBackup:async options=>{calls.push({...options});return {success:true,message:'已保存'}}})
  await ui.click('安全与设置')
  await ui.click('导出完整备份')
  assert.match(ui.find('[role=dialog]').textContent,/节点凭据，请勿公开分享/)
  const history=ui.find('[role=dialog] input')
  assert.equal(history.checked,true)
  history.click()
  await ui.click('确认导出')
  await ui.click('导出脱敏模板')
  assert.deepEqual(calls,[{mode:'full',includeTrafficHistory:false},{mode:'sanitized_template',includeTrafficHistory:false}])
})

test('M5 恢复先校验和预览，确认后才调用，模板仅规则，失败不报成功',async t=>{
  let preview={valid:false,error:'文件损坏'}
  const calls=[]
  const ui=await mount(t,{
    PickAndPreviewBackup:async()=>preview,
    RestoreBackup:async(...args)=>{calls.push(args);return args[1]==='full'?{success:true,requiresReconnect:true,message:'恢复完成'}:{success:false,message:'恢复失败，原配置未更改'}},
  })
  await ui.click('安全与设置')
  await ui.click('从备份恢复')
  assert.match(ui.text(),/文件损坏/)
  assert.equal(ui.button('确认恢复'),undefined)
  preview={valid:true,filePath:'fixture',mode:'full',nodeCount:2,subscriptionCount:1,customRuleCount:3,trafficDayCount:7}
  await ui.click('从备份恢复')
  assert.match(ui.text(),/订阅 1 · 节点 2 · 自定义规则 3 · 流量 7 天/)
  await ui.click('取消')
  assert.equal(calls.length,0)
  await ui.click('从备份恢复')
  await ui.click('确认恢复')
  assert.match(ui.text(),/请手动重连/)
  preview.mode='sanitized_template'
  await ui.click('从备份恢复')
  await ui.click('确认导入规则')
  assert.match(ui.text(),/恢复失败，原配置未更改/)
  assert.deepEqual(calls,[['fixture','full'],['fixture','rules_only']])
})

test('M7 强调色与减少动态效果持久化，Esc 只关顶层弹窗或搜索',async t=>{
  let pending=null
  const ui=await mount(t,{
    GetPendingDeepLink:async()=>pending,
    DismissPendingDeepLink:async()=>{pending=null},
    UpdateSettings:async s=>{ui.state.settings=s},
  })
  const escape=()=>ui.window.dispatchEvent(new ui.window.KeyboardEvent('keydown',{key:'Escape',bubbles:true}))
  await ui.click('安全与设置')
  await ui.click('冰川极光')
  await until(()=>ui.state.settings.accentColor==='glacier' && ui.doc.documentElement.dataset.accent==='glacier','强调色未保存或未渲染')
  await ui.click('开启')
  await until(()=>ui.state.settings.reducedMotion==='on' && ui.doc.documentElement.dataset.motion==='on','减少动态效果未保存或未渲染')
  assert.equal(ui.doc.documentElement.dataset.accent,'glacier')
  assert.equal(ui.doc.documentElement.dataset.motion,'on')
  await ui.click('导出完整备份')
  pending={pendingId:'top',scheme:'elevenbox',maskedUrl:'https://test/•••'}
  ui.window.fire('deeplink:pending',{pendingId:'top'})
  await until(()=>ui.doc.querySelectorAll('[role=dialog]').length===2,'缺少叠层')
  escape()
  await until(()=>ui.doc.querySelectorAll('[role=dialog]').length===1,'Esc 连锁关闭')
  escape()
  await until(()=>!ui.find('[role=dialog]'),'第二层未关闭')
  ui.state.nodes[0].server='fixture.test'
  await ui.click('节点与订阅')
  const search=ui.find('input[placeholder^=搜索]')
  search.focus()
  ui.enter(search,'example')
  escape()
  await until(()=>!search.value,'Esc 未清除搜索')
})

test('r3 首页断开隐藏技术信息并保留两种 TUN 授权操作', async t => {
  const ui = await mount(t, { GetRuntimeStatus: async () => ({ connected: false, canUseTun: false }) })
  assert.equal(ui.find('main h1'), null)
  assert.ok(ui.button('一键总览'))
  assert.doesNotMatch(ui.text(), /期望接管方式|实际端口|运行内核/)
  // Default Bento screen keeps TUN takeover clean; clicking unauthorized TUN opens auth guide
  assert.equal(ui.button('授权安装'), undefined)
  await ui.click('TUN 全局')
  assert.ok(ui.button('授权安装') && ui.button('提权重启'))
})

test('r3 首页已连接不插入裸状态行，技术信息在设置查看', async t => {
  const ui = await mount(t, { GetRuntimeStatus: async () => ({ connected: true, canUseTun: true, activeMixedPort: 7999, activeCorePath: 'example.exe' }) })
  assert.doesNotMatch(ui.text(), /期望接管方式|实际端口|运行内核|全局接管需授权/)
  await ui.click('安全与设置')
  assert.match(ui.text(), /example.exe/)
})

test('节点导入默认单行，批量内容自动展开，切换不丢草稿，成功复位', async t => {
  const ui = await mount(t)
  await ui.click('节点与订阅')
  await ui.click('+ 导入订阅')
  const field = ui.find('#import-content')
  const note = ui.find('input[placeholder="分组备注（可选）"]')
  const toggle = ui.button('多行 / 批量')
  const draft = 'ss://one\nss://two\n{"outbounds":[]}'
  assert.equal(field.rows, 1)
  assert.equal(ui.button('导入').disabled, true)
  ui.enter(note, 'test')
  ui.enter(field, draft)
  await until(() => field.rows === 3, '未自动展开')
  await ui.click('多行 / 批量')
  assert.equal(toggle.getAttribute('aria-expanded'), 'false')
  assert.equal(field.rows, 1)
  assert.equal(field.value, draft)
  await ui.click('多行 / 批量')
  let sent
  ui.app.ImportContent = async (...args) => { sent = args; return 2 }
  await ui.click('导入')
  await until(() => field.rows === 1 && !field.value && !note.value, '导入成功未复位')
  assert.deepEqual(sent, ['test', draft])
})

test('v0.5.1 首页顶栏方案 B：正常/未连接隐藏徽章与急救按钮，异常/回滚/未知态弹出且恢复后收起', async t => {
  const ui = await mount(t, {
    GetRuntimeStatus: async () => ({ connected: false, healthStatus: 'idle' }),
  })
  // Normal disconnected
  assert.doesNotMatch(ui.text(), /网络健康|待检测|自检已关闭|网络急救/)
  assert.equal(ui.button('网络急救'), undefined)

  // Normal connected + healthy
  Object.assign(ui.runtime, { connected: true, healthStatus: 'healthy' })
  ui.state.settings.autoHealthCheck = true
  ui.app.GetRuntimeStatus = async () => ({ ...ui.runtime })
  await ui.window.tick()
  await delay(30)
  assert.doesNotMatch(ui.text(), /网络健康|待检测|自检已关闭|网络急救/)

  // Degraded -> show anomaly badge and emergency button
  ui.runtime.healthStatus = 'degraded'
  await ui.window.tick()
  await until(() => ui.text().includes('网络异常') && Boolean(ui.button('网络急救')), '降级态未弹出异常徽章与急救按钮')

  // Rolled back -> show rolled_back badge and emergency button
  ui.runtime.healthStatus = 'rolled_back'
  await ui.window.tick()
  await until(() => ui.text().includes('网络异常（已回滚）') && Boolean(ui.button('网络急救')), '回滚态未弹出异常徽章与急救按钮')

  // Back to healthy -> auto-hide
  ui.runtime.healthStatus = 'healthy'
  await ui.window.tick()
  await until(() => !ui.text().includes('网络异常') && !ui.button('网络急救'), '恢复后未自动收起')

  // lastError -> show anomaly badge and emergency button
  ui.runtime.lastError = 'boom'
  await ui.window.tick()
  await until(() => ui.text().includes('网络异常') && Boolean(ui.button('网络急救')), 'lastError 未弹出')
  ui.runtime.lastError = ''
  await ui.window.tick()
  await until(() => !ui.button('网络急救'), '清除 lastError 后未收起')

  // systemProxyError -> show
  ui.runtime.systemProxyError = 'proxy err'
  await ui.window.tick()
  await until(() => ui.text().includes('网络异常') && Boolean(ui.button('网络急救')), 'systemProxyError 未弹出')
  ui.runtime.systemProxyError = ''
  await ui.window.tick()
  await until(() => !ui.button('网络急救'), '清除 systemProxyError 后未收起')

  // tunError -> show
  ui.runtime.tunError = 'tun err'
  await ui.window.tick()
  await until(() => ui.text().includes('网络异常') && Boolean(ui.button('网络急救')), 'tunError 未弹出')
  ui.runtime.tunError = ''
  await ui.window.tick()
  await until(() => !ui.button('网络急救'), '清除 tunError 后未收起')

  // statusUnknown -> show
  ui.app.GetRuntimeStatus = async () => { throw Error('offline') }
  await ui.window.tick()
  await until(() => ui.text().includes('状态未知') && Boolean(ui.button('网络急救')), '状态未知未弹出')

  // Settings page emergency button remains always available
  await ui.click('安全与设置')
  assert.ok(ui.button('一键网络急救'))
})

test('v0.5.1 侧边栏移除技术副标题且分流免责说明使用小字号', async t => {
  const ui = await mount(t)
  const sidebarText = ui.find('aside').textContent
  assert.match(sidebarText, /ElevenBox/)
  assert.doesNotMatch(sidebarText, /sing-box|免提权 TUN|管理员模式|前端交互预览版/)
  await ui.click('可视化分流')
  const disclaimer = [...ui.doc.querySelectorAll('p')].find(p =>
    p.textContent.includes('仅供参考，未完整模拟广告、外部规则集、IP 和进程规则。实际出站请查看实时诊断。')
  )
  assert.ok(disclaimer, '未找到分流免责说明')
  assert.match(disclaimer.className, /text-\[11px\]/)
})

test('侧栏收起与窄窗临时收起互不覆盖，短标签仍可访问全部页面', async t => {
  const ui = await mount(t)
  const aside = ui.find('aside')
  const resize = async width => {
    ui.window.innerWidth = width
    ui.window.dispatchEvent(new ui.window.Event('resize'))
    await delay(15)
  }
  const fold = ui.find('aside header button')
  assert.equal(aside.dataset.collapsed, 'false')
  assert.doesNotMatch(aside.textContent, /vTest|node|尚未选择节点/)
  await resize(759)
  assert.ok(fold.disabled)
  assert.equal(aside.dataset.collapsed, 'true')
  assert.equal(aside.querySelector('nav').textContent, '总览节点分流诊断设置')
  fold.click()
  await resize(760)
  assert.equal(aside.dataset.collapsed, 'false')
  fold.click()
  await resize(759)
  await resize(761)
  assert.equal(aside.dataset.collapsed, 'true')
  for (const item of aside.querySelectorAll('nav button')) {
    item.click()
    await until(() => item.getAttribute('aria-current') === 'page', item.title)
    assert.equal(aside.querySelectorAll('[aria-current]').length, 1)
    if (item.title !== '一键总览') assert.equal(ui.find('main h1').textContent, item.title)
  }
  assert.match(ui.find('main').textContent, /当前 vTest/)
  fold.click()
  await until(() => aside.dataset.collapsed === 'false', '展开失败')
})

test('侧栏隐藏正常状态后仍显示异常，断开恢复后收起，排查可进入实时诊断', async t => {
  const ui = await mount(t)
  const status = () => ui.find('aside .eb-connection')
  assert.equal(status()?.title, '已连接 · 保护中')
  await ui.click('安全与设置')
  const showNormal = () => ui.find('input[aria-label="显示正常连接状态"]')
  assert.equal(showNormal()?.className.includes('eb-switch-input'), true)
  showNormal().click()
  await delay(15)
  assert.equal(Boolean(status()), false)
  assert.equal(showNormal()?.checked, false)
  for (const failure of [{ healthStatus: 'rolled_back' }, { lastError: 'private' },
    { healthStatus: 'degraded' }, { systemProxyError: 'private' }, { tunError: 'private' }]) {
    ui.app.GetRuntimeStatus = async () => ({ ...ui.runtime, ...failure })
    await ui.window.tick()
    await until(() => status()?.title === '连接异常 · 去排查', '应显示异常')
    assert.doesNotMatch(ui.find('aside').textContent, /private|node/)
    ui.app.GetRuntimeStatus = async () => ({ connected: false })
    await ui.window.tick()
    await until(() => !status(), '异常恢复后应尊重隐藏偏好')
    assert.equal(Boolean(status()), false)
  }
  ui.app.GetRuntimeStatus = async () => { throw Error('unavailable') }
  await ui.window.tick()
  await until(() => status()?.title === '连接异常 · 去排查', '读取失败不能沿用旧状态')
  status().click()
  await until(() => ui.find('main h1')?.textContent === '实时诊断', '排查应进入诊断')
})

test('侧栏主题复用设置写入，单击当前主题无写入，收起后可切回', async t => {
  const ui = await mount(t)
  const writes = []
  ui.app.UpdateSettings = async settings => {
    writes.push(settings.theme)
    assert.equal(settings.mixedPort, 7890)
    ui.state.settings = settings
  }
  await ui.click('浅色')
  await ui.click('深色')
  await until(() => ui.doc.documentElement.classList.contains('dark'), '未切换至深色')
  ui.find('aside header button').click()
  await until(() => ui.find('aside [title="切换到浅色"]'), '未显示主题键')
  ui.find('aside [title="切换到浅色"]').click()
  await until(() => !ui.doc.documentElement.classList.contains('dark'), '未切换至浅色')
  assert.deepEqual(writes, ['dark', 'light'])
})

test('代理范围联动汇总和双榜，节点与环图固定，偏好跨页面保留', async t => {
  const now = new Date()
  const date = [now.getFullYear(), String(now.getMonth()+1).padStart(2,'0'), String(now.getDate()).padStart(2,'0')].join('-')
  const item = label => ({key:label,label,upload:1,download:1,total:2})
  const bytes = {upload:30,download:70,proxy:{upload:10,download:50},detailBytes:100}
  const ui = await mount(t, {
    GetTrafficHistory: async () => [{date,...bytes,byGroup:{1:{...bytes,groupName:'group1'}}}],
    GetTrafficBreakdown: async () => ({
      hasBreakdown:true,proxyUpload:10,proxyDownload:50,directUpload:20,directDownload:15,
      unattributedUpload:0,unattributedDownload:5,proxyRanksIncomplete:true,
      proxyTopApps:[item('proxy.exe')],proxyTopDomains:[item('proxy.test')],
      topApps:[item('direct.exe')],topDomains:[item('direct.test')],topNodes:[item('Node-A')],
    }),
  })
  const pref = new Map()
  Object.defineProperty(ui.window,'localStorage',{value:{getItem:k=>pref.get(k),setItem:(k,v)=>pref.set(k,v)}})
  await until(()=>ui.text().includes('proxy.exe'),'未默认展示代理')
  await ui.click('完整统计与趋势 ↗')
  const cards = () => ui.find('[aria-label="流量汇总"]').textContent
  assert.match(cards(),/60.0 B.*50.0 B.*10.0 B.*60.0 B/)
  const info = ui.find('[aria-label="流量统计说明"]')
  info.click()
  await until(()=>ui.text().includes('缺少部分代理榜明细'),'缺少历史说明')
  info.dispatchEvent(new ui.window.KeyboardEvent('keydown',{key:'Escape',bubbles:true}))
  await until(()=>!ui.find('#traffic-help'),'无法关闭说明')
  await ui.click('按域名')
  assert.match(ui.text(),/proxy.test/)
  await ui.click('全部流量')
  assert.match(cards(),/100 B.*70.0 B.*30.0 B.*100 B/)
  assert.match(ui.text(),/60.0%.*35.0%.*5.0%.*direct.test/)
  await ui.click('按节点')
  await ui.click('仅代理')
  assert.match(ui.text(),/60.0%.*固定仅代理.*Node-A/)
  await ui.click('全部流量')
  await ui.click('实时诊断')
  await ui.click('一键总览')
  await ui.click('完整统计与趋势 ↗')
  await until(()=>ui.text().includes('direct.exe'),'未保留全部流量偏好')
})

test('近七天跨日与分组保留历史缺口，今日合计独立于统计周期', async t => {
  const key = offset => {
    const d = new Date()
    d.setDate(d.getDate()+offset)
    return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-')
  }
  const legacy = {upload:5,download:15,groupName:'group2'}
  const known = {upload:5,download:35,detailBytes:40,proxy:{upload:2,download:8},groupName:'group1'}
  const ui = await mount(t, {GetTrafficHistory:async()=>[
    {date:key(-1),...known,byGroup:{1:known}},
    {date:key(0),upload:10,download:50,detailBytes:40,proxy:known.proxy,byGroup:{1:known,2:legacy}},
  ]})
  await ui.click('完整统计与趋势 ↗')
  await ui.click('近 7 天')
  const cards = () => ui.find('[aria-label="流量汇总"]').textContent
  assert.match(cards(),/20.0 B.*16.0 B.*4.00 B.*10.0 B/)
  const choose = name => [...ui.doc.querySelectorAll('button[aria-pressed] span')].find(el=>el.textContent===name).click()
  choose('group2')
  await until(()=>cards().includes('今日合计—'),'旧数据被误算为代理')
  await ui.click('全部流量')
  assert.match(cards(),/20.0 B.*15.0 B.*5.00 B.*20.0 B/)
  choose('group1')
  await until(()=>cards().includes('80.0 B'),'分组全量不匹配')
  await ui.click('仅代理')
  await ui.click('上个月')
  assert.match(cards(),/今日合计10.0 B/)
})

test('v0.5.4 三套主题色收敛、默认瑞士墨白与旧值安全兼容映射', async t => {
  const cases = [
    [undefined, 'swiss'],
    ['swiss', 'swiss'],
    ['glacier', 'glacier'],
    ['emerald', 'emerald'],
    ['sky', 'glacier'],
    ['indigo', 'glacier'],
    ['amber', 'swiss'],
    ['rose', 'swiss'],
    ['unknown-color', 'swiss'],
  ]
  for (const [raw, expected] of cases) {
    const ui = await mount(t, {
      GetState: async () => ({
        selectedNodeId: 'a',
        nodes: [{ id: 'a', name: 'node', protocol: 'ss', subscriptionId: '1', port: 80 }],
        subscriptions: [],
        settings: { theme: 'light', accentColor: raw, mixedPort: 7890, clashApiPort: 9090, allowLan: false, corePath: '', logLevel: 'info' },
        routing: { mode: 'rule', customRules: [] },
        trafficHistory: [],
      }),
    })
    await until(() => ui.doc.documentElement.dataset.accent === expected, `raw=${raw} expected=${expected}`)
    assert.equal(ui.doc.documentElement.dataset.accent, expected, `raw=${raw}`)
    if (raw === undefined) {
      await ui.click('安全与设置')
      assert.ok(ui.button('瑞士墨白'))
      assert.ok(ui.button('冰川极光'))
      assert.ok(ui.button('松雾青瓷'))
      assert.equal(ui.button('晴空蓝'), undefined)
      assert.equal(ui.button('靛紫'), undefined)
      assert.equal(ui.button('琥珀橙'), undefined)
      assert.equal(ui.button('珊瑚红'), undefined)
    }
  }
})

test('v0.5.4 左侧主控卡方案 1：无小字、无本次统计带，快捷换线筛选与点击热切换', async t => {
  // 1) 单节点边界态：不渲染快捷换线行
  const single = await mount(t, {
    GetState: async () => ({
      selectedNodeId: 'only',
      nodes: [{ id: 'only', name: '唯一节点', protocol: 'vless', port: 443, latencyMs: 32, speedBps: 0 }],
      subscriptions: [],
      settings: { theme: 'light', accentColor: 'swiss', mixedPort: 7890, clashApiPort: 9090, allowLan: false, corePath: '', logLevel: 'info' },
      routing: { mode: 'rule', customRules: [] },
      trafficHistory: [],
    }),
  })
  assert.equal(single.find('[aria-label="快捷换线"]'), null, '总节点数 <= 1 时不应渲染快捷换线')
  assert.equal(single.find('[aria-label="本次会话流量"]'), null, '方案 1 不应渲染本次会话统计带')
  assert.doesNotMatch(single.text(), /国内网站直连 · 海外服务自动加速|全部流量经由代理转发|所有流量直接访问本地网络/)

  // 2) 多节点候选排序：排除当前节点 -> 优先已收藏 -> 按有效延迟升序补齐 -> 点击热切换
  let activeId = 'n1'
  const selectedCalls = []
  const multi = await mount(t, {
    GetState: async () => ({
      selectedNodeId: activeId,
      nodes: [
        { id: 'n1', name: 'US · 洛杉矶专线', protocol: 'vless', port: 443, latencyMs: 46, speedBps: 18400000 },
        { id: 'n2', name: 'SG · 新加坡备用', protocol: 'trojan', port: 443, latencyMs: 0, speedBps: 0 },
        { id: 'n3', name: 'JP · 东京高延迟', protocol: 'ss', port: 443, pinned: true, latencyMs: 182, speedBps: 0 },
        { id: 'n4', name: 'HK · 香港极速', protocol: 'vless', port: 443, latencyMs: 28, speedBps: 0 },
        { id: 'n5', name: 'TW · 台北高速', protocol: 'vless', port: 443, latencyMs: 65, speedBps: 0 },
      ],
      subscriptions: [],
      settings: { theme: 'light', accentColor: 'swiss', mixedPort: 7890, clashApiPort: 9090, allowLan: false, corePath: '', logLevel: 'info' },
      routing: { mode: 'rule', customRules: [] },
      trafficHistory: [],
    }),
    GetRuntimeStatus: async () => ({
      connected: true,
      healthStatus: 'healthy',
      activeNodeId: activeId,
      activeNodeName: activeId,
      uptimeSeconds: 120,
      downloadTotal: 1524713390,
      uploadTotal: 195035136,
    }),
    SelectNode: async id => {
      selectedCalls.push(id)
      activeId = id
    },
  })
  const seg = multi.find('[aria-label="分流模式"]')
  assert.ok(seg && seg.className.includes('eb-seg-3'), '分流模式条缺少 eb-seg-3 撑满样式')
  const quick = () => [...multi.find('[aria-label="快捷换线"]').querySelectorAll('button')]
  assert.equal(quick().length, 2, '应最多展示 2 枚快捷换线胶囊')
  // 第 1 枚应为已收藏的 JP (182 ms)，第 2 枚按有效延迟最小补齐为 HK (28 ms)
  assert.match(quick()[0].textContent, /JP · 东京高延迟.*182 ms/)
  assert.match(quick()[1].textContent, /HK · 香港极速.*28 ms/)

  // 点击第 2 枚胶囊热切换至 HK，原 US (46 ms) 自动进入候选池（取代原 HK）
  quick()[1].click()
  await until(() => selectedCalls.includes('n4') && quick()[1].textContent.includes('US · 洛杉矶专线'), '点击快捷换线后未完成切换与候选回填')
  assert.match(quick()[0].textContent, /JP · 东京高延迟.*182 ms/)
  assert.match(quick()[1].textContent, /US · 洛杉矶专线.*46 ms/)

  // 3) 仅 1 个备用节点且无延迟记录：仅渲染 1 枚且按原顺序展示，不渲染空占位
  const twoNodes = await mount(t, {
    GetState: async () => ({
      selectedNodeId: 'a',
      nodes: [
        { id: 'a', name: '节点 A', protocol: 'vless', port: 443, latencyMs: 0, speedBps: 0 },
        { id: 'b', name: '节点 B', protocol: 'vless', port: 443, latencyMs: 0, speedBps: 0 },
      ],
      subscriptions: [],
      settings: { theme: 'light', accentColor: 'swiss', mixedPort: 7890, clashApiPort: 9090, allowLan: false, corePath: '', logLevel: 'info' },
      routing: { mode: 'rule', customRules: [] },
      trafficHistory: [],
    }),
  })
  const oneChip = [...twoNodes.find('[aria-label="快捷换线"]').querySelectorAll('button')]
  assert.equal(oneChip.length, 1, '仅 1 个备用节点时只应渲染 1 枚胶囊')
  assert.equal(oneChip[0].textContent.trim(), '节点 B')
})

function parseThemeBlock(css, marker) {
  const start = css.indexOf(marker)
  assert.ok(start >= 0, '缺少主题块 ' + marker)
  const open = css.indexOf('{', start)
  let depth = 0
  for (let i = open; i < css.length; i++) {
    if (css[i] === '{') depth++
    else if (css[i] === '}') {
      depth--
      if (depth === 0) return css.slice(open + 1, i)
    }
  }
  assert.fail('主题块未闭合 ' + marker)
}

function parseCustomProps(block) {
  const props = {}
  for (const match of block.matchAll(/--([a-zA-Z0-9-]+)\s*:\s*([^;]+);/g)) props['--' + match[1]] = match[2].trim()
  return props
}

function parseColor(raw) {
  const value = String(raw).trim()
  if (value.startsWith('#')) {
    const hex = value.slice(1)
    if (hex.length === 3) return [0, 1, 2].map(i => parseInt(hex[i] + hex[i], 16)).concat(1)
    return [parseInt(hex.slice(0, 2), 16), parseInt(hex.slice(2, 4), 16), parseInt(hex.slice(4, 6), 16), 1]
  }
  const match = value.match(/^rgba?\(([^)]+)\)$/i)
  assert.ok(match, '无法解析颜色 ' + raw)
  const parts = match[1].replace(/\//g, ' ').split(/[,\s]+/).filter(Boolean)
  const alpha = parts.length > 3 ? (parts[3].endsWith('%') ? Number(parts[3].slice(0, -1)) / 100 : Number(parts[3])) : 1
  return [Number(parts[0]), Number(parts[1]), Number(parts[2]), alpha]
}

function compositeOver(fg, bg) {
  const a = fg[3]
  return [0, 1, 2].map(i => fg[i] * a + bg[i] * (1 - a)).concat(1)
}

function luminance(rgb) {
  const channel = value => {
    const c = value / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(rgb[0]) + 0.7152 * channel(rgb[1]) + 0.0722 * channel(rgb[2])
}

function contrastRatio(a, b) {
  const l1 = luminance(a)
  const l2 = luminance(b)
  return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05)
}

test('v0.5.5 全站悬浮态守卫、主题 hover 令牌与对比度达标', () => {
  const css = readFileSync(new URL('../src/index.css', import.meta.url), 'utf8').replace(/\r\n/g, '\n')
  const sidebar = readFileSync(new URL('../src/components/sidebar.css', import.meta.url), 'utf8').replace(/\r\n/g, '\n')
  assert.match(css, /\.eb-seg > button:hover:not\(:disabled\):not\(\.is-active\):not\(\[aria-pressed="true"\]\):not\(\.eb-selected\)/)
  assert.match(css, /\.eb-choice:hover:not\(:disabled\):not\(\.is-active\):not\(\[aria-pressed="true"\]\):not\(\.eb-selected\)/)
  assert.doesNotMatch(css, /\.eb-seg > button:hover:not\(:disabled\)\s*\{/)
  assert.doesNotMatch(css, /\.eb-choice:hover:not\(:disabled\)\s*\{/)
  assert.match(css, /\.eb-seg > button\[aria-pressed="true"\]:hover:not\(:disabled\)/)
  assert.match(css, /main \.eb-choice\[aria-pressed="true"\]:hover/)
  assert.match(css, /\.eb-table tbody tr:hover[\s\S]*?--eb-ink-muted:\s*var\(--eb-ink-sub\)/)
  assert.match(css, /color:\s*var\(--eb-danger-ink,\s*var\(--eb-danger\)\)/)
  assert.match(sidebar, /button:enabled:hover:not\(\[aria-current\]\)/)
  assert.match(sidebar, /nav button\[aria-current\]:hover[\s\S]*?var\(--eb-act-hover-bg\)/)

  const themes = [
    ['swiss-light', ':root,\n:root[data-accent="swiss"]', null],
    ['swiss-dark', ':root.dark,\n:root.dark[data-accent="swiss"]', null],
    ['glacier-light', ':root[data-accent="glacier"]', null],
    ['glacier-dark', ':root.dark[data-accent="glacier"]', null],
    ['emerald-light', ':root[data-accent="emerald"]', null],
    ['emerald-dark', ':root.dark[data-accent="emerald"]', null],
  ]
  for (const [name, marker] of themes) {
    const props = parseCustomProps(parseThemeBlock(css, marker))
    for (const token of ['--eb-act-hover-bg', '--eb-act-hover-ink', '--eb-select-hover-bg', '--eb-select-hover-ink']) {
      assert.ok(props[token], `${name} 缺少 ${token}`)
    }
    const surface = parseColor(props['--eb-surface-2'])
    for (const [bgToken, inkToken] of [
      ['--eb-act-hover-bg', '--eb-act-hover-ink'],
      ['--eb-select-hover-bg', '--eb-select-hover-ink'],
    ]) {
      const bg = parseColor(props[bgToken])
      const ink = parseColor(props[inkToken])
      const bgSolid = bg[3] < 1 ? compositeOver(bg, surface) : bg
      const inkSolid = ink[3] < 1 ? compositeOver(ink, bgSolid) : ink
      const ratio = contrastRatio(bgSolid, inkSolid)
      assert.ok(ratio >= 4.5, `${name} ${bgToken}/${inkToken} 对比度不足: ${ratio.toFixed(2)}`)
    }
    if (name === 'swiss-light') {
      assert.equal(props['--eb-act-hover-bg'].toUpperCase(), '#27272A')
      assert.equal(props['--eb-act-hover-ink'].toUpperCase(), '#FFFFFF')
      assert.equal(props['--eb-select-hover-bg'].toUpperCase(), '#27272A')
      assert.equal(props['--eb-select-hover-ink'].toUpperCase(), '#FFFFFF')
    }
    if (name === 'swiss-dark') {
      assert.equal(props['--eb-act-hover-bg'].toUpperCase(), '#E4E4E7')
      assert.equal(props['--eb-act-hover-ink'].toUpperCase(), '#09090B')
      assert.equal(props['--eb-select-hover-bg'].toUpperCase(), '#E4E4E7')
      assert.equal(props['--eb-select-hover-ink'].toUpperCase(), '#09090B')
    }
  }
  // 危险按钮文字在三套浅色主题继承的 root token 上达到 AA 对比度
  const rootProps = parseCustomProps(parseThemeBlock(css, ':root,\n:root[data-accent="swiss"]'))
  const dangerInk = parseColor(rootProps['--eb-danger-ink'])
  const dangerSoft = compositeOver(parseColor(rootProps['--eb-danger-soft']), parseColor(rootProps['--eb-surface']))
  assert.ok(contrastRatio(dangerInk, dangerSoft) >= 4.5, '浅色危险按钮对比度不足')
})

test('v0.5.5 节点编辑入口、原值提示、覆写保存与一键恢复', async t => {
  const ui = await mount(t)
  ui.state.nodes = [{
    id: 'a',
    name: '当前名称',
    protocol: 'trojan',
    server: 'preferred.example.com',
    port: 8443,
    tls: true,
    network: 'ws',
    sni: 'cdn.example.com',
    host: 'edge.example.com',
    subscriptionId: '1',
    groupName: 'group1',
    latencyMs: 28,
    speedBps: 1000,
  }]
  ui.state.baseValues = {
    a: { name: '原名称', server: 'origin.example.com', port: 443, sni: 'sni.origin.example.com', host: 'origin.example.com' },
  }
  ui.state.nodeOverrides = {
    '1': { a: { name: '当前名称', server: 'preferred.example.com', port: 8443, sni: 'cdn.example.com', host: 'edge.example.com' } },
  }
  const calls = []
  let resets = 0
  ui.app.UpdateNodeOverride = async (id, patch) => {
    calls.push([id, patch])
    const base = ui.state.baseValues[id]
    const node = ui.state.nodes.find(item => item.id === id)
    const scope = ui.state.nodeOverrides?.['1'] ?? {}
    const ov = { ...(scope[id] ?? {}) }
    for (const [key, value] of Object.entries(patch)) {
      if (value === null) delete ov[key]
      else ov[key] = value
    }
    if (Object.keys(ov).length) ui.state.nodeOverrides = { ...ui.state.nodeOverrides, '1': { ...scope, [id]: ov } }
    else ui.state.nodeOverrides = undefined
    Object.assign(node, {
      name: ov.name ?? base.name,
      server: ov.server ?? base.server,
      port: ov.port ?? base.port,
      sni: ov.sni ?? base.sni,
      host: ov.host ?? base.host,
    })
    return { ok: true, reconnected: false, node: structuredClone(node) }
  }
  ui.app.ResetNodeOverride = async id => {
    resets++
    const base = ui.state.baseValues[id]
    const node = ui.state.nodes.find(item => item.id === id)
    Object.assign(node, { name: base.name, server: base.server, port: base.port, sni: base.sni, host: base.host })
    ui.state.nodeOverrides = undefined
    return { ok: true, reconnected: false, node: structuredClone(node) }
  }
  await ui.click('节点与订阅')
  await ui.window.tick()
  await until(() => ui.text().includes('已改'), '节点卡片未显示已改微标')
  const edit = ui.find('button[title="编辑节点配置"]')
  assert.ok(edit, '缺少节点编辑入口')
  edit.click()
  await until(() => ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '未打开编辑节点配置弹窗')
  let dialog = ui.find('[role="dialog"][aria-label="编辑节点配置"]')
  assert.match(dialog.textContent, /编辑节点配置/)
  assert.match(dialog.textContent, /trojan/)
  assert.match(dialog.textContent, /group1/)
  assert.match(dialog.textContent, /原订阅值：原名称/)
  assert.match(dialog.textContent, /原订阅值：origin\.example\.com/)
  assert.match(dialog.textContent, /原订阅值：sni\.origin\.example\.com/)
  assert.match(dialog.textContent, /原订阅值：origin\.example\.com/)
  assert.match(dialog.textContent, /修改地址\/端口\/SNI\/Host 保存后将自动重连生效/)
  assert.equal(ui.find('#node-edit-name').value, '当前名称')
  assert.equal(ui.find('#node-edit-server').value, 'preferred.example.com')
  assert.equal(ui.find('#node-edit-port').value, '8443')
  assert.equal(ui.find('#node-edit-sni').value, 'cdn.example.com')
  assert.equal(ui.find('#node-edit-host').value, 'edge.example.com')
  assert.ok(ui.button('恢复订阅原值'))

  // Client validation blocks save and does not call backend.
  ui.enter(ui.find('#node-edit-port'), '70000')
  ui.button('保存').click()
  await until(() => dialog.textContent.includes('端口必须在 1-65535 之间'), '端口校验错误不可见')
  assert.equal(calls.length, 0)

  // Save server + port changes only.
  ui.enter(ui.find('#node-edit-port'), '9443')
  ui.enter(ui.find('#node-edit-server'), 'better.example.com')
  ui.button('保存').click()
  await until(() => calls.length === 1, '节点覆写未提交')
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0])), ['a', { server: 'better.example.com', port: 9443 }])
  await until(() => !ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '保存后弹窗未关闭')

  // Per-field restore then save sends null for server.
  ui.find('button[title="编辑节点配置"]').click()
  await until(() => ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '未重新打开弹窗')
  dialog = ui.find('[role="dialog"][aria-label="编辑节点配置"]')
  assert.equal(ui.find('#node-edit-server').value, 'better.example.com')
  ui.find('button[title="恢复服务器地址原值"]').click()
  await until(() => ui.find('#node-edit-server').value === 'origin.example.com', '单字段还原未更新草稿')
  ui.button('保存').click()
  await until(() => calls.length === 2, '单字段还原未提交')
  assert.deepEqual(JSON.parse(JSON.stringify(calls[1])), ['a', { server: null }])
  await until(() => !ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '单字段还原后弹窗未关闭')

  // Reset all overrides restores source values and hides the badge.
  ui.find('button[title="编辑节点配置"]').click()
  await until(() => ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '未打开重置弹窗')
  ui.button('恢复订阅原值').click()
  await until(() => resets === 1 && !ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '一键恢复未生效')
  await until(() => !ui.text().includes('已改'), '恢复后仍显示已改微标')
  assert.equal(ui.state.nodes[0].server, 'origin.example.com')
  assert.equal(ui.state.nodes[0].name, '原名称')
})

test('v0.5.5 无 TLS 或非传输节点隐藏 SNI 与 Host 字段', async t => {
  const ui = await mount(t)
  ui.state.nodes = [{
    id: 'a', name: 'SS 节点', protocol: 'ss', server: 'ss.example.com', port: 8388,
    tls: false, subscriptionId: '1', groupName: 'group1', latencyMs: 20, speedBps: 0,
  }]
  await ui.click('节点与订阅')
  await ui.window.tick()
  await until(() => ui.find('button[title="编辑节点配置"]'), '缺少编辑入口')
  ui.find('button[title="编辑节点配置"]').click()
  await until(() => ui.find('[role="dialog"][aria-label="编辑节点配置"]'), '未打开编辑弹窗')
  assert.ok(ui.find('#node-edit-name'))
  assert.ok(ui.find('#node-edit-server'))
  assert.ok(ui.find('#node-edit-port'))
  assert.equal(ui.find('#node-edit-sni'), null)
  assert.equal(ui.find('#node-edit-host'), null)
  assert.equal(ui.button('恢复订阅原值'), undefined)
})

test('v0.5.5 刷新订阅存在孤儿覆写时提供克制的非阻塞提示', async t => {
  const ui = await mount(t)
  const refreshed = []
  ui.app.RefreshSubscriptionDetailed = async id => {
    refreshed.push(id)
    return { count: 2, unmatchedOverrideCount: 1 }
  }
  await ui.click('节点与订阅')
  const group1 = [...ui.doc.querySelectorAll('button[aria-pressed]')].find(button => button.textContent.includes('group1'))
  assert.ok(group1, '缺少 group1 分组胶囊')
  group1.click()
  await until(() => ui.find('button[title="更新「group1」分组的订阅节点"]'), '缺少单组刷新按钮')
  ui.find('button[title="更新「group1」分组的订阅节点"]').click()
  await until(() => ui.text().includes('1 条自定义修改暂未匹配新节点，已保留'), '缺少孤儿覆写提示')
  assert.deepEqual(refreshed, ['1'])
  assert.match(ui.text(), /共更新 2 个节点/)
  assert.equal(ui.find('[role="dialog"]'), null)
})

test('v0.5.7 同源 SYSPROXY_FAILED 错误仅渲染 1 条横幅且保留重试与急救按钮', async t => {
  const ui = await mount(t)
  // 正常态零横幅
  assert.equal(ui.doc.querySelectorAll('[role="alert"]').length, 0)
  assert.equal(ui.button('一键重试'), undefined)
  assert.equal(ui.button('网络急救'), undefined)

  // 同源 systemProxyError + configWarnings[SYSPROXY_FAILED] + 重复 lastError
  ui.runtime.systemProxyError = '修改 macOS 系统代理需要管理员权限（建议开启 TUN 全局模式或使用管理员账户）（exit status 14）'
  ui.runtime.lastError = '启用系统代理失败: ' + ui.runtime.systemProxyError
  ui.runtime.configWarnings = [{
    code: 'SYSPROXY_FAILED',
    title: '系统代理异常',
    detail: ui.runtime.systemProxyError,
    level: 'error',
    action: 'retry_takeover',
  }]
  await ui.window.tick()
  await until(() => ui.text().includes('系统代理异常'), '缺少系统代理异常横幅')

  const alerts = ui.doc.querySelectorAll('[role="alert"]')
  assert.equal(alerts.length, 1, '同源 SYSPROXY_FAILED 不得渲染多条重复 alert 横幅')
  assert.equal([...ui.doc.querySelectorAll('button')].filter(b => b.textContent.trim() === '一键重试').length, 1)
  assert.equal([...ui.doc.querySelectorAll('button')].filter(b => b.textContent.trim() === '网络急救').length, 1)
  assert.match(alerts[0].textContent, /修改 macOS 系统代理需要管理员权限/)
  assert.doesNotMatch(ui.text(), /网络异常 · 启用系统代理失败/)
})

test('v0.5.7 存在独立非同源错误时与 SYSPROXY_FAILED 并存不丢信息', async t => {
  const ui = await mount(t)
  ui.runtime.systemProxyError = 'exit status 14'
  ui.runtime.lastError = '节点握手超时，请更换节点'
  ui.runtime.configWarnings = [{
    code: 'SYSPROXY_FAILED',
    title: '系统代理异常',
    detail: 'exit status 14',
    level: 'error',
    action: 'retry_takeover',
  }]
  await ui.window.tick()
  await until(() => ui.text().includes('系统代理异常') && ui.text().includes('节点握手超时，请更换节点'), '独立错误不应丢失')
  assert.equal([...ui.doc.querySelectorAll('button')].filter(b => b.textContent.trim() === '一键重试').length, 1)
  assert.ok([...ui.doc.querySelectorAll('button')].filter(b => b.textContent.trim() === '网络急救').length >= 1)
})

test('v0.5.9 导入抽屉默认收起，点击展开收起，零节点自动展开', async t => {
  const ui = await mount(t)
  await ui.click('节点与订阅')
  const toggle = ui.button('+ 导入订阅')
  assert.ok(toggle, '缺少导入入口')
  assert.equal(toggle.getAttribute('aria-expanded'), 'false')
  assert.equal(ui.find('#import-drawer').getAttribute('aria-hidden'), 'true')
  await ui.click('+ 导入订阅')
  assert.equal(ui.button('收起导入').getAttribute('aria-expanded'), 'true')
  assert.equal(ui.find('#import-drawer').getAttribute('aria-hidden'), 'false')
  assert.ok(ui.find('#import-content'))
  await ui.click('收起导入')
  assert.equal(ui.button('+ 导入订阅').getAttribute('aria-expanded'), 'false')

  ui.state.nodes = []
  await ui.window.tick()
  await ui.window.tick()
  await until(() => ui.find('main h1')?.textContent === '节点与订阅' && ui.button('收起导入')?.getAttribute('aria-expanded') === 'true', '零节点未自动展开导入')
})

test('v0.5.9 测速与选最快只作用于当前分组', async t => {
  const latencyCalls = []
  const speedCalls = []
  const selected = []
  let fastest = 0
  const ui = await mount(t)
  ui.state.selectedNodeId = 'a1'
  ui.state.nodes = [
    { id: 'a1', name: 'A1', protocol: 'ss', subscriptionId: '1', port: 80, latencyMs: 80, speedBps: 1000, server: 'a1.test' },
    { id: 'a2', name: 'A2', protocol: 'ss', subscriptionId: '1', port: 80, latencyMs: 40, speedBps: 2000, server: 'a2.test' },
    { id: 'b1', name: 'B1', protocol: 'ss', subscriptionId: '2', port: 80, latencyMs: 10, speedBps: 9000, server: 'b1.test' },
  ]
  ui.app.GetState = async () => structuredClone(ui.state)
  ui.app.TestLatencyGroup = async id => { latencyCalls.push(id); return structuredClone(ui.state.nodes) }
  ui.app.TestSpeedGroup = async id => {
    speedCalls.push(id)
    ui.state.nodes = ui.state.nodes.map(node => ({
      ...node,
      latencyMs: node.subscriptionId === id || id === 'all'
        ? (node.id === 'a2' ? 30 : node.id === 'b1' ? 8 : 70)
        : node.latencyMs,
      speedBps: node.subscriptionId === id || id === 'all'
        ? (node.id === 'a2' ? 3000 : node.id === 'b1' ? 99000 : 1000)
        : node.speedBps,
    }))
    return structuredClone(ui.state.nodes)
  }
  ui.app.SelectFastestNode = async () => { fastest++; return 'b1' }
  ui.app.SelectNode = async id => { selected.push(id); ui.state.selectedNodeId = id }
  await ui.window.tick()
  await ui.click('节点与订阅')
  const group1 = [...ui.doc.querySelectorAll('button[aria-pressed]')].find(button => button.textContent.includes('group1'))
  group1.click()
  await until(() => ui.button('测延迟') && ui.button('选最快'), '未显示分组测速栏')
  await ui.click('测延迟')
  await until(() => latencyCalls.length === 1, '未触发分组测延迟')
  assert.deepEqual(latencyCalls, ['1'])
  await ui.click('测网速')
  await until(() => speedCalls.length === 1, '未触发分组测网速')
  assert.deepEqual(speedCalls, ['1'])
  await ui.click('选最快')
  await until(() => selected.length === 1, '未在当前分组优选')
  assert.equal(fastest, 0)
  assert.deepEqual(speedCalls, ['1', '1'])
  assert.deepEqual(selected, ['a2'])
  assert.equal(ui.state.selectedNodeId, 'a2')
})

test('v0.5.9 清空失败与 DNS、卸载服务均需二次确认，术语与分流页一致', async t => {
  let failedClears = 0
  let dnsClears = 0
  let uninstalls = 0
  const ui = await mount(t, {
    GetFailedConnections: async () => ({ available: true, items: [{ id: 'f', host: 'fail.test', status: 'failed', failReason: '超时' }] }),
    GetDnsRecords: async () => ({ available: true, items: [{ id: 'd', domain: 'dns.test', time: 'now', qtype: 'A', answers: ['1.1.1.1'], status: 'ok' }] }),
    ClearFailedConnections: async () => { failedClears++ },
    ClearDnsRecords: async () => { dnsClears++ },
    UninstallTunHelper: async () => { uninstalls++ },
    GetConnections: async () => [{ id: 'c', host: 'site.test', destination: 'site.test', network: 'tcp', rule: 'r', chain: 'proxy', download: 1, upload: 1, start: 'now' }],
  })
  await ui.click('实时诊断')
  assert.ok(ui.button('+ 强制直连'))
  assert.ok(ui.button('+ 强制代理'))
  assert.equal(Boolean(ui.button('+白名单')), false)
  assert.equal(Boolean(ui.button('+黑名单')), false)
  await ui.click('失败记录 (1)')
  ui.window.confirm = () => false
  await ui.click('清空失败记录')
  assert.equal(failedClears, 0)
  ui.window.confirm = () => true
  await ui.click('清空失败记录')
  await until(() => failedClears === 1, '确认后未清空失败记录')
  await ui.click('DNS 查询 (1)')
  ui.window.confirm = () => false
  await ui.click('清空 DNS 记录')
  assert.equal(dnsClears, 0)
  ui.window.confirm = () => true
  await ui.click('清空 DNS 记录')
  await until(() => dnsClears === 1, '确认后未清空 DNS')

  Object.defineProperty(ui.window.navigator, 'platform', { value: 'Win32' })
  ui.runtime.connected = false
  ui.runtime.helperInstalled = true
  ui.runtime.helperRunning = true
  ui.app.GetRuntimeStatus = async () => ({ ...ui.runtime })
  await ui.window.tick()
  await ui.click('安全与设置')
  await until(() => ui.button('卸载'), '未显示卸载')
  await ui.click('卸载')
  assert.equal(uninstalls, 0)
  assert.match(ui.find('[role="alertdialog"]').textContent, /卸载后台免密授权服务/)
  await ui.click('取消')
  assert.doesNotMatch(ui.find('aside').textContent, /显示正常连接状态/)
  assert.equal(ui.find('input[aria-label="显示正常连接状态"]')?.className.includes('eb-switch-input'), true)
  const exportBtn = ui.button('导出完整备份')
  assert.ok(exportBtn.className.includes('eb-btn-ghost'))
  assert.equal(exportBtn.className.includes('eb-btn-solid'), false)
})

test('v0.5.9 首页优选带文案，分流添加规则与内置名单位置调整', async t => {
  const ui = await mount(t)
  assert.ok(ui.button('优选'))
  assert.match(ui.button('优选').textContent, /优选/)
  assert.equal(Boolean(ui.button('查看历史')), false)
  await ui.click('可视化分流')
  const add = ui.button('+ 添加自定义规则')
  assert.ok(add)
  const card = [...ui.doc.querySelectorAll('.eb-card')].find(el => el.textContent.includes('自定义规则列表'))
  assert.ok(card.contains(add), '添加规则未放在规则列表卡片')
  const builtin = [...ui.doc.querySelectorAll('.eb-card')].find(el => el.textContent.includes('内置分流开关'))
  assert.ok(builtin.textContent.includes('查看内置名单'))
  const switches = builtin.textContent
  assert.ok(switches.indexOf('国内大厂直连') < switches.indexOf('局域网直连'))
  assert.ok(builtin.querySelector('button').textContent.includes('查看内置名单') || [...builtin.querySelectorAll('button')].some(b => b.textContent.includes('查看内置名单')))
})

test('v0.5.12 专属线路空态、快捷添加、隐藏已添加预设且无 emoji', async t => {
  const ui = await mount(t, {
    GetBuiltinServicePresets: async () => ([
      { id: 'chatgpt', name: 'ChatGPT / OpenAI', badge: 'GPT', domains: ['openai.com', 'chatgpt.com'] },
      { id: 'claude', name: 'Claude / Anthropic', badge: 'CL', domains: ['claude.ai'] },
      { id: 'youtube', name: 'YouTube', badge: 'YT', domains: ['youtube.com'] },
    ]),
  })
  ui.app.UpdateRouting = async routing => { ui.state.routing = routing }
  ui.app.SetServiceRouteNode = async (serviceId, nodeId) => {
    const route = ui.state.routing.serviceRoutes.find(item => item.serviceId === serviceId)
    route.nodeId = nodeId
  }
  ui.state.routing.serviceRoutes = []
  await ui.click('可视化分流')
  const card = [...ui.doc.querySelectorAll('.eb-card')].find(el => el.textContent.includes('应用 / 服务专属线路'))
  assert.ok(card, '未找到专属线路卡片')
  assert.match(card.textContent, /为指定服务单独分配出口节点，其余走默认节点/)
  assert.match(card.textContent, /默认主节点/)
  assert.equal(/[\u{1F300}-\u{1FAFF}]/u.test(card.textContent), false)
  assert.ok(ui.button('ChatGPT / OpenAI') || [...card.querySelectorAll('button')].some(b => b.textContent.includes('ChatGPT / OpenAI')))
  const addChat = [...card.querySelectorAll('button')].find(b => b.textContent.includes('ChatGPT / OpenAI'))
  addChat.click()
  await delay(20)
  await until(() => (ui.state.routing.serviceRoutes || []).some(r => r.serviceId === 'chatgpt'), '未添加 ChatGPT 专属线路')
  await until(() => ![...ui.doc.querySelectorAll('button')].some(b => b.textContent.includes('ChatGPT / OpenAI') && b.className.includes('eb-scene-chip')), '已添加预设仍显示在快捷添加带')
})

test('v0.5.12 节点下线回退提示、仅直连暂停、命中检测与双 Tab 名单', async t => {
  const ui = await mount(t, {
    GetBuiltinServicePresets: async () => ([
      { id: 'chatgpt', name: 'ChatGPT / OpenAI', badge: 'GPT', domains: ['chatgpt.com'] },
      { id: 'claude', name: 'Claude / Anthropic', badge: 'CL', domains: ['claude.ai'] },
    ]),
    GetBuiltinCNDomainGroups: async () => ([{ category: '百度系', domains: ['baidu.com'] }]),
    TestDomainRoute: async input => ({
      domain: input, action: 'proxy', reason: '专属线路 chatgpt.com · 命中「ChatGPT / OpenAI」→ 出口：node',
      serviceName: 'ChatGPT / OpenAI', nodeName: 'node',
    }),
    SetRoutingMode: async mode => { ui.state.routing.mode = mode },
  })
  ui.state.nodes = [
    { id: 'a', name: 'node', protocol: 'ss', subscriptionId: '1', port: 80 },
  ]
  ui.state.routing.serviceRoutes = [
    { serviceId: 'chatgpt', nodeId: 'a', nodeName: 'node', enabled: true },
    { serviceId: 'claude', nodeId: 'gone', nodeName: '旧节点', enabled: true },
  ]
  await ui.click('可视化分流')
  assert.match(ui.text(), /原绑定节点「旧节点」已下线，已自动回退至默认节点/)
  const tester = ui.doc.querySelector('input[placeholder*="测试任意网站走向"]')
  ui.enter(tester, 'chatgpt.com')
  await ui.click('估算域名走向')
  await until(() => ui.text().includes('专属线路 chatgpt.com · 命中「ChatGPT / OpenAI」→ 出口：node'), '未显示专属线路命中结果')
  assert.equal((ui.text().match(/专属线路 chatgpt.com · 命中「ChatGPT \/ OpenAI」→ 出口：node/g) || []).length, 1, '专属线路命中结果重复展示')
  assert.equal(ui.text().includes('走代理节点 chatgpt.com'), false, '命中专属线路时仍重复展示动作和域名')
  const directCard = [...ui.doc.querySelectorAll('button')].find(el => el.textContent.includes('仅直连') && el.textContent.includes('所有流量直接访问本地网络'))
  assert.ok(directCard, '未找到仅直连模式卡')
  directCard.click()
  await delay(20)
  await until(() => ui.text().includes('专属线路已暂停'), '仅直连未提示专属线路暂停')
  await ui.click('查看内置名单')
  await until(() => ui.text().includes('专属服务预设（2 组）') && ui.text().includes('国内直连名单'), '未打开双 Tab 内置名单')
  await ui.click('国内直连名单')
  await until(() => ui.text().includes('baidu.com'), '国内直连名单 Tab 未显示')
})

test('v0.5.13 十一组预设含 Google 与 Grok，快捷带与名单同步', async t => {
  const ui = await mount(t)
  await ui.click('可视化分流')
  await until(() => ui.text().includes('Grok / xAI') && ui.text().includes('Google'), '未展示 Google / Grok 预设')
  const card = [...ui.doc.querySelectorAll('.eb-card')].find(el => el.textContent.includes('应用 / 服务专属线路'))
  assert.ok(card, '未找到专属线路卡片')
  const chips = [...card.querySelectorAll('.eb-scene-chip')].map(el => el.textContent)
  for (const name of ['ChatGPT / OpenAI', 'Claude / Anthropic', 'Gemini / AI Studio', 'Grok / xAI', 'Google', 'Cursor / Copilot', 'YouTube', 'Netflix', 'Telegram', 'X / Twitter', 'GitHub']) {
    assert.ok(chips.some(text => text.includes(name)), '快捷添加带缺少 ' + name)
  }
  assert.equal(chips.length, 11, '快捷添加带预设数量不是 11')
  await ui.click('查看内置名单')
  await until(() => ui.text().includes('专属服务预设（11 组）'), '名单未显示 11 组预设')
  assert.ok(ui.text().includes('grok.com') && ui.text().includes('google.com') && ui.text().includes('sora.com'), '名单未列出新增域名')
})

test('v0.5.13 实时诊断出站链显示服务名和节点名且无裸 node-node-', async t => {
  const ui = await mount(t, {
    GetBuiltinServicePresets: async () => ([
      { id: 'chatgpt', name: 'ChatGPT / OpenAI', badge: 'GPT', domains: ['chatgpt.com'] },
    ]),
    GetConnections: async () => ([
      { id: 'c-scene', host: 'chatgpt.com', destination: '104.18.32.47:443', network: 'TCP', rule: 'domain_suffix', chain: 'node-node-abc123 → scene-chatgpt', download: 10, upload: 2, start: 'now' },
      { id: 'c-direct', host: 'www.bilibili.com', destination: '119.29.29.29:443', network: 'TCP', rule: 'CN', chain: 'direct', download: 8, upload: 1, start: 'now' },
    ]),
  })
  ui.state.nodes = [
    { id: 'node-abc123', name: '美国硅谷 AI 专线 04', protocol: 'ss', subscriptionId: '1', port: 80 },
  ]
  if (ui.window.tick) await ui.window.tick()
  await delay(20)
  await ui.click('实时诊断')
  await until(() => ui.text().includes('ChatGPT / OpenAI 专线') && ui.text().includes('美国硅谷 AI 专线 04'), '列表未显示可读出站链')
  assert.equal(ui.text().includes('node-node-'), false, '列表仍出现裸 node-node-')
  const row = [...ui.doc.querySelectorAll('tr')].find(el => el.textContent.includes('chatgpt.com'))
  assert.ok(row, '未找到 ChatGPT 连接行')
  row.click()
  await until(() => ui.text().includes('出站链') && ui.text().includes('ChatGPT / OpenAI 专线 → 美国硅谷 AI 专线 04'), '详情抽屉未显示可读出站链')
  assert.equal(ui.text().includes('node-node-'), false, '详情抽屉仍出现裸 node-node-')
})

test('v0.5.15 设置页 IPv6 处理模式默认防泄漏且文案完整', async t => {
  const ui = await mount(t)
  await ui.click('安全与设置')
  await until(() => ui.text().includes('IPv6 处理模式'), '设置页未显示 IPv6 处理模式')
  assert.ok(ui.text().includes('默认接管并拦截 IPv6 以防 GPT 地区报错且兼容纯 IPv4 节点；有纯 IPv6 节点可选双栈代理'), '副标题不完整')
  const select = ui.doc.querySelector('select[aria-label="IPv6 处理模式"]')
  assert.ok(select, '未找到 IPv6 处理模式下拉')
  assert.equal(select.value, 'block', 'IPv6 处理模式默认应为 block')
  assert.equal(select.className.includes('eb-sel'), true, '下拉样式未对齐 TUN 协议栈模式')
  const labels = [...select.options].map(opt => opt.textContent)
  assert.equal(labels.includes('防泄漏 · 仅走 IPv4（推荐）'), true, '缺少 block 选项文案')
  assert.equal(labels.includes('双栈代理（支持纯 IPv6 节点）'), true, '缺少 proxy 选项文案')
  assert.equal(labels.includes('关闭接管（纯 IPv4 兼容）'), true, '缺少 off 选项文案')
})

test('v0.5.14 默认节点出站链方向为 默认节点 → 节点名', async t => {
  const ui = await mount(t, {
    GetBuiltinServicePresets: async () => ([
      { id: 'chatgpt', name: 'ChatGPT / OpenAI', badge: 'GPT', domains: ['chatgpt.com'] },
    ]),
    GetConnections: async () => ([
      { id: 'c-default', host: 'api.github.com', destination: '140.82.114.6:443', network: 'TCP', rule: 'proxy', chain: 'node-a → proxy', download: 10, upload: 2, start: 'now' },
      { id: 'c-scene', host: 'chatgpt.com', destination: '104.18.32.47:443', network: 'TCP', rule: 'domain_suffix', chain: 'node-a → scene-chatgpt', download: 8, upload: 1, start: 'now' },
    ]),
  })
  await ui.click('实时诊断')
  await until(() => ui.text().includes('默认节点 → node') && ui.text().includes('ChatGPT / OpenAI 专线 → node'), '出站链方向未与专属线路对齐')
  assert.equal(ui.text().includes('node → 默认节点'), false, '默认节点出站链仍是旧方向')
})

test('活跃连接保持已有行顺序，悬停不增减提示行，移开后一次合并', async t => {
  const row = id => ({ id, host: id + '.test', destination: '127.0.0.1', network: 'TCP',
    rule: 'rule', chain: 'direct', upload: 0, download: 0, start: 'now' })
  let rows = [row('a'), row('b')]
  const ui = await mount(t, { GetConnections: async () => rows })
  await ui.click('实时诊断')
  const table = ui.find('.eb-active-table')
  const list = table.parentElement
  const hint = list.previousElementSibling
  const hosts = () => [...table.querySelectorAll('tbody td:nth-child(2) button')].map(b => b.textContent)
  const first = table.querySelector('tbody tr')
  assert.deepEqual(hosts(), ['a.test', 'b.test'])
  list.dispatchEvent(new ui.window.MouseEvent('mouseover', { bubbles: true }))
  await until(() => hint.textContent.includes('移开恢复'), '悬停时应原位更新提示')
  assert.equal(list.previousElementSibling, hint)
  rows = [row('c'), row('b'), { ...row('a'), rule: 'updated' }]
  await ui.window.tick()
  await delay(15)
  assert.deepEqual(hosts(), ['a.test', 'b.test'])
  assert.ok(ui.button('活跃连接 (2)'))
  list.dispatchEvent(new ui.window.MouseEvent('mouseout', { bubbles: true }))
  await until(() => ui.button('活跃连接 (3)'), '移开没有合并数据')
  assert.deepEqual(hosts(), ['a.test', 'b.test', 'c.test'])
  assert.equal(table.querySelector('tbody tr'), first)
  assert.match(first.textContent, /updated/)
  rows = [row('c'), row('b')]
  await ui.window.tick()
  await until(() => hosts().length === 2, '已关闭的连接未移除')
  assert.deepEqual(hosts(), ['b.test', 'c.test'])
})

test('活跃连接读取失败保留上次快照，日志失败不影响连接，正常空快照清除旧行', async t => {
  const row = { id: 'x', host: 'active.test', destination: '127.0.0.1', network: 'TCP',
    rule: 'rule', chain: 'direct', upload: 1, download: 2, start: 'now' }
  const ui = await mount(t, { GetConnections: async () => [row] })
  await ui.click('实时诊断')
  const table = ui.find('.eb-active-table')
  assert.match(table.textContent, /active\.test/)
  ui.app.GetConnections = async () => { throw Error('读取超时') }
  await ui.window.tick()
  await until(() => ui.text().includes('读取超时'), '没有显示快照错误')
  assert.match(ui.text(), /显示上次快照/)
  assert.equal(ui.find('.eb-active-table'), table)
  assert.match(table.textContent, /active\.test/)
  ui.runtime.telemetryError = '内核暂不可用'
  ui.app.GetConnections = async () => []
  await ui.click('重试')
  assert.match(ui.text(), /内核暂不可用/)
  assert.match(table.textContent, /active\.test/)
  ui.runtime.telemetryError = ''
  ui.app.GetLogs = async () => { throw Error('日志读取失败') }
  ui.app.GetConnections = async () => [{ ...row, host: 'updated.test' }]
  await ui.window.tick()
  await until(() => table.textContent.includes('updated.test'), '日志失败阻塞了连接刷新')
  assert.doesNotMatch(ui.text(), /日志读取失败|显示上次快照/)
  ui.app.GetConnections = async () => []
  await ui.window.tick()
  await until(() => table.textContent.includes('暂无连接数据'), '正常空列表仍在显示旧连接')
  assert.equal(ui.find('.eb-active-table'), table)
  await ui.click('运行日志 (0)')
  assert.match(ui.text(), /日志读取失败/)
})

test('断开时解除暂停并清空活跃连接，重新连接不复用旧快照', async t => {
  const row = { id: 'x', host: 'old.test', destination: '127.0.0.1', network: 'TCP',
    rule: 'rule', chain: 'direct', upload: 1, download: 2, start: 'now' }
  const ui = await mount(t, { GetConnections: async () => [row] })
  await ui.click('实时诊断')
  await ui.click('暂停采样')
  ui.runtime.connected = false
  await ui.window.tick()
  await until(() => ui.button('暂停采样')?.disabled, '断开后未复位')
  assert.doesNotMatch(ui.text(), /old\.test/)
  ui.runtime.connected = true
  ui.app.GetConnections = async () => { throw Error('等待新数据') }
  await ui.window.tick()
  await until(() => ui.text().includes('等待新数据'), '未显示重新连接后的读取错误')
  assert.doesNotMatch(ui.text(), /old\.test|显示上次快照|暂无连接数据/)
})
