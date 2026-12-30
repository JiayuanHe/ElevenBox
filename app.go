package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"elevenbox/internal/config"
	"elevenbox/internal/core"
	"elevenbox/internal/helper"
	"elevenbox/internal/model"
	"elevenbox/internal/network"
	"elevenbox/internal/speedtest"
	"elevenbox/internal/storage"
	"elevenbox/internal/subscription"
	"elevenbox/internal/tray"
	"elevenbox/internal/updater"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes ElevenBox backend capabilities to the Wails frontend.
type App struct {
	metering     bool
	desktop      desktopState
	preview      previewState
	batchMu      sync.Mutex
	schemeMu     sync.Mutex
	ctx          context.Context
	store        *storage.Store
	runner       *core.Runner
	guard        *network.Guard
	trayMgr      *tray.Manager
	helperClient *helper.Client

	mu                   sync.RWMutex
	sessionMu            sync.Mutex
	connecting           bool
	systemProxyOn        bool
	tunActive            bool
	tunRoute             *network.TUNRoute
	activeMixedPort      int
	activeNode           string
	proxyError, tunError string
	exit                 exitCache
	speed                speedManager
	links                linkQueue
	importMu             sync.Mutex
	quitting             bool
	justUpdated          bool
	startHidden          bool
	trayBusy             bool
	healthStatus         string
	lastError            string

	helperProbeMu        sync.Mutex
	helperProbeAt        time.Time
	helperInstalledCache bool
	helperRunningCache   bool

	updateMu    sync.RWMutex
	updating    bool
	updateState model.UpdateProgress
}

func NewApp() *App {
	store, err := storage.NewStore()
	if err != nil {
		panic(fmt.Sprintf("初始化配置存储失败: %v", err))
	}

	runner := core.NewRunner(store.BaseDir())
	helperClient := helper.NewClient()
	runner.SetHelperClient(helperClient)
	guard := network.NewGuard()
	guard.SetHelper(helperSysProxy{client: helperClient})

	app := &App{
		store:        store,
		runner:       runner,
		guard:        guard,
		helperClient: helperClient,
		healthStatus: "idle",
		updateState: model.UpdateProgress{
			Status: "idle",
		},
	}

	// Anti-disconnect protection: if sing-box crashes unexpectedly, immediately restore OS network!
	runner.SetUnexpectedExitHandler(func(err error) {
		time.Sleep(80 * time.Millisecond)
		app.sessionMu.Lock()
		defer app.sessionMu.Unlock()
		if runner.IsRunning() {
			return
		}
		detail := runner.LastErrorLine()
		reason := fmt.Sprintf("%v", err)
		if detail != "" {
			reason = detail
		}
		app.mu.Lock()
		wasSysProxy := app.systemProxyOn
		if app.tunActive {
			app.tunError = core.Redact(reason)
		}
		app.systemProxyOn = false
		app.tunActive = false
		app.clearActiveLocked()
		app.healthStatus = "rolled_back"
		app.lastError = fmt.Sprintf("内核意外退出，已触发网络恢复：%s", reason)
		app.mu.Unlock()
		tray.SetConnected(false)

		if wasSysProxy {
			_, err := guard.DisableSystemProxySafe()
			app.recordProxy(err)
		}
		runner.AddLog("warn", "guard", "检测到内核异常退出，已触发防断网自动回滚")
	})

	app.trayMgr = tray.New(tray.Callbacks{
		IsConnected: func() bool {
			return app.runner.IsRunning()
		},
		OnShow: func() {
			app.ShowMainWindow()
		},
		OnToggleProxy: app.toggleFromTray,
		OnEmergency: func() {
			_ = app.EmergencyNetworkRecover()
		},
		OnQuit: func() {
			app.QuitApp()
		},
	})

	return app
}

func (a *App) toggleFromTray() {
	a.mu.Lock()
	if a.trayBusy || a.connecting || a.quitting {
		a.mu.Unlock()
		return
	}
	a.trayBusy = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.trayBusy = false; a.mu.Unlock() }()
	var err error
	if a.runner.IsRunning() {
		err = a.Disconnect()
	} else {
		err = a.Connect()
	}
	if err != nil && !errors.Is(err, network.ErrTUNCancelled) {
		a.runner.AddLog("warn", "tray", err.Error())
		a.ShowMainWindow()
		if a.ctx != nil {
			_, _ = wailsRuntime.MessageDialog(a.ctx, wailsRuntime.MessageDialogOptions{Type: wailsRuntime.WarningDialog, Title: "代理切换未完成", Message: err.Error(), Buttons: []string{"确定"}})
		}
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.startDesktop()
	a.mu.Lock()
	a.metering = true
	a.mu.Unlock()
	go a.runMeter(ctx)
	if restored, err := a.guard.DisableSystemProxySafe(); err != nil {
		a.recordProxy(err)
		a.runner.AddLog("warn", "guard", "恢复上次系统代理失败："+err.Error())
	} else if restored {
		a.runner.AddLog("info", "guard", "已恢复上次异常退出前的系统代理")
	}
	a.runner.AddLog("info", "app", fmt.Sprintf("ElevenBox %s 已启动，防断网护航与托盘驻留就绪", updater.CurrentVersion))
	if notice := a.store.RecoveryNotice(); notice != "" {
		a.runner.AddLog("warn", "storage", notice)
	}
	if a.justUpdated {
		a.runner.AddLog("info", "updater", fmt.Sprintf("已成功完成在线更新，当前版本：%s", updater.CurrentVersion))
	}

	// Start the native tray or menu bar item.
	if a.trayMgr != nil {
		a.trayMgr.Start()
		if a.startHidden {
			tray.SetBackground(true)
		}
	}

	st := a.store.GetState()
	// Sync Windows startup registry entry with saved setting (default enabled)
	if err := network.SetAutoStart(st.Settings.AutoStart); err != nil {
		a.runner.AddLog("warn", "app", fmt.Sprintf("同步开机自启设置失败: %v", err))
	}

	// Apply saved window theme (dark by default, light for daytime white style)
	a.applyWindowTheme(st.Settings.Theme)

	go func() {
		// Re-apply taskbar/window icon shortly after window creation finishes
		time.Sleep(350 * time.Millisecond)
		if a.trayMgr != nil {
			a.trayMgr.SetTheme(st.Settings.Theme)
		}
		if p, ok := a.runner.ResolveCorePath(st.Settings.CorePath); ok {
			a.runner.AddLog("info", "core", fmt.Sprintf("sing-box 内核已就绪: %s", p))
		}
		if a.justUpdated && a.helperClient.IsInstalled() && !a.helperClient.IsAvailable() {
			if err := a.InstallTunHelper(); err != nil {
				a.runner.AddLog("warn", "helper", err.Error())
			}
		}
		// Auto-connect on launch if enabled and nodes exist (admin or Helper service allows silent TUN boot)
		if st.Settings.AutoConnectOnStart && len(st.Nodes) > 0 {
			if st.Settings.TunEnabled && !a.canUseTun() {
				a.runner.AddLog("warn", "app", "开机自启跳过 TUN 自动连接（需管理员权限或安装 TUN 后台护航服务），可在主界面手动授权")
			} else {
				time.Sleep(600 * time.Millisecond)
				if err := a.connect(false); err != nil {
					a.runner.AddLog("warn", "app", fmt.Sprintf("启动自动连接未成功: %v", err))
				}
			}
		}

		// Auto-refresh stale remote subscriptions (> 24h) in background if enabled
		if st.Settings.AutoRefreshSubs {
			time.Sleep(2 * time.Second)
			a.autoRefreshStaleSubscriptions()
		}

		// Silent background GitHub release check (runs after auto-connect settles so proxy can accelerate GitHub)
		if st.Settings.AutoCheckUpdate {
			time.Sleep(2 * time.Second)
			if info, err := a.checkForUpdate(true); err == nil && info.HasUpdate {
				a.runner.AddLog("info", "updater", fmt.Sprintf("检测到 GitHub 新版本 %s（当前 %s），可在「安全与设置」中一键更新", info.LatestVersion, info.CurrentVersion))
			}
		}
	}()

	// Start low-overhead background health watchdog for automatic node failover
	go a.runFailoverWatchdog()
}

// beforeClose intercepts the window close button (X): hides to system tray unless quitting explicitly.
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	a.mu.RLock()
	quitting := a.quitting
	a.mu.RUnlock()
	if quitting {
		return false
	}

	if runtime.GOOS == "darwin" || a.store.GetState().Settings.MinimizeToTray {
		a.emit("system:visibility", false)
		wailsRuntime.WindowHide(ctx)
		tray.SetBackground(true)
		return true
	}
	return false
}

// ShowMainWindow restores and focuses the main window from the system tray.
func (a *App) ShowMainWindow() {
	if a.ctx == nil {
		return
	}
	tray.SetBackground(false)
	wailsRuntime.WindowUnminimise(a.ctx)
	wailsRuntime.WindowShow(a.ctx)
	a.emit("system:visibility", true)
	if runtime.GOOS == "darwin" {
		wailsRuntime.Show(a.ctx)
	}
}

// QuitApp truly terminates ElevenBox (invoked from system tray context menu).
func (a *App) QuitApp() {
	a.mu.Lock()
	if a.quitting {
		a.mu.Unlock()
		return
	}
	a.quitting = true
	a.mu.Unlock()
	a.CancelSpeedTest()

	if a.trayMgr != nil {
		a.trayMgr.Stop()
	}
	a.store.Flush()
	_ = a.Disconnect()
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

func (a *App) shutdown(_ context.Context) {
	a.stopDesktop()
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	a.CancelSpeedTest()
	if a.trayMgr != nil {
		a.trayMgr.Stop()
	}
	a.store.Flush()
	_ = a.Disconnect()
}

// GetState returns the persisted nodes, subscriptions, routing rules, and settings.
func (a *App) GetState() model.AppState {
	state := a.store.GetState()
	state.BaseValues = a.store.BaseValues()
	state.Routing.ServiceRoutes = config.NormalizeServiceRoutes(state.Routing.ServiceRoutes)
	if state.Routing.ServiceRoutes == nil {
		state.Routing.ServiceRoutes = []model.ServiceRouteRule{}
	}
	return state
}

// GetRuntimeStatus returns real-time status, traffic speeds, and health state.
func (a *App) GetRuntimeStatus() model.RuntimeStatus {
	state := a.store.GetState()
	corePath, installed := a.runner.ResolveCorePath(state.Settings.CorePath)
	a.mu.RLock()
	metering := a.metering
	a.mu.RUnlock()
	if !metering {
		a.sampleTraffic()
	}
	sample := a.runner.Snapshot()
	a.mu.RLock()
	port, activeID, proxyErr, tunErr := a.activeMixedPort, a.activeNode, a.proxyError, a.tunError
	a.mu.RUnlock()
	running := a.runner.IsRunning()
	if !running {
		port = 0
		activeID = ""
		sample = core.Telemetry{}
	}
	if activeID != "" {
		state.SelectedNodeID = activeID
	}

	activeName := ""
	for _, n := range state.Nodes {
		if n.ID == state.SelectedNodeID {
			activeName = n.Name
			break
		}
	}
	a.mu.RLock()
	connecting := a.connecting
	sysProxy := running && a.systemProxyOn
	tunActive := running && a.tunActive
	health := a.healthStatus
	lastErr := a.lastError
	a.mu.RUnlock()

	isAdmin := network.IsAdmin()
	helperInstalled, helperRunning := a.probeHelperStatus(false)

	return model.RuntimeStatus{
		ConfigWarnings:    runtimeWarnings(installed || sample.ViaHelper, port, state.Settings.MixedPort, proxyErr, tunErr, sample.Error),
		ActiveMixedPort:   port,
		ActiveCorePath:    sample.CorePath,
		ViaHelper:         sample.ViaHelper,
		TelemetryError:    sample.Error,
		TelemetryLastOkAt: sample.LastOK,
		SystemProxyError:  proxyErr,
		TunError:          tunErr,
		Connected:         running,
		Connecting:        connecting,
		CoreInstalled:     installed,
		CorePath:          corePath,
		ActiveNodeID:      state.SelectedNodeID,
		ActiveNodeName:    activeName,
		RoutingMode:       string(state.Routing.Mode),
		SystemProxyOn:     sysProxy,
		TunActive:         tunActive,
		IsAdmin:           isAdmin,
		HelperInstalled:   helperInstalled,
		HelperRunning:     helperRunning,
		CanUseTun:         isAdmin || helperRunning,
		HealthStatus:      health,
		LastError:         core.Redact(lastErr),
		UptimeSeconds:     a.runner.UptimeSeconds(),
		UploadSpeed:       sample.UpSpeed,
		DownloadSpeed:     sample.DownSpeed,
		UploadTotal:       sample.UpTotal,
		DownloadTotal:     sample.DownTotal,
	}
}

// GetConnections reads the latest snapshot without consuming any traffic deltas.
func (a *App) GetConnections() []model.ConnectionInfo {
	return a.runner.Connections()
}

func (a *App) GetFailedConnections() core.DiagnosticList[model.ConnectionInfo] {
	return a.runner.Failed()
}
func (a *App) GetDnsRecords() core.DiagnosticList[core.DnsRecord] { return a.runner.DNS() }
func (a *App) ClearDnsRecords()                                   { a.runner.ClearDiagnostics(true) }
func (a *App) ClearFailedConnections()                            { a.runner.ClearDiagnostics(false) }

// GetLogs returns recent structured logs.
func (a *App) GetLogs() []model.LogEntry {
	return a.runner.GetLogs()
}

// Connect performs one-click connection with optional auto-best node selection and anti-disconnect self-check.
func (a *App) Connect() error { return a.connect(true) }

func (a *App) connect(interactive bool) error {
	return a.connectSession(interactive, nil)
}

// A watchdog repair may only replace the very session it checked.
func (a *App) connectSession(interactive bool, repair *network.TUNRoute) (result error) {
	a.mu.Lock()
	if a.connecting || a.quitting {
		a.mu.Unlock()
		return errors.New("正在连接中，请稍候")
	}
	if repair != nil && a.tunRoute != repair {
		a.mu.Unlock()
		return nil
	}
	a.connecting = true
	a.lastError = ""
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.connecting = false
		a.mu.Unlock()
	}()

	state := a.store.GetState()
	if repair != nil && (!state.Settings.TunEnabled || !state.Settings.AutoFailover) {
		return nil
	}
	if len(state.Nodes) == 0 {
		return errors.New("请先导入订阅链接或节点后再开启代理")
	}

	// Auto-select best node if none selected
	selectedNode, found := findNodeByID(state.Nodes, state.SelectedNodeID)
	if !found {
		if state.Settings.AutoSelectBest {
			if !a.batchMu.TryLock() {
				return errSpeedBusy
			}
			corePath, installed := a.runner.ResolveCorePath(state.Settings.CorePath)
			var tested []model.Node
			if installed {
				tested = speedtest.TestLatencyFast(corePath, filepath.Join(a.store.BaseDir(), "tmp"), state.Nodes)
			} else {
				tested = speedtest.TestAll(state.Nodes)
			}
			a.batchMu.Unlock()
			bestID := speedtest.PickBestNode(tested)
			if bestID == "" {
				bestID = tested[0].ID
			}
			_ = a.store.Update(func(s *model.AppState) {
				applySelectedBestNode(s, tested, bestID)
			})
			state = a.store.GetState()
		} else {
			_ = a.store.Update(func(s *model.AppState) {
				s.SelectedNodeID = s.Nodes[0].ID
			})
			state = a.store.GetState()
		}
		selectedNode, _ = findNodeByID(state.Nodes, state.SelectedNodeID)
	}

	a.mu.RLock()
	alreadyTUN := a.tunActive
	a.mu.RUnlock()
	if state.Settings.TunEnabled {
		defer func() {
			if result != nil {
				a.recordTun(result)
			}
		}()
	}
	if state.Settings.TunEnabled && !alreadyTUN && repair == nil {
		path, _ := a.runner.ResolveCorePath(state.Settings.CorePath)
		if err := network.CheckTUNConflicts(a.ctx, path, interactive); err != nil {
			a.runner.AddLog("warn", "guard", err.Error())
			return fmt.Errorf("%w: %w", errTUNPreflight, err)
		}
	}
	if runtime.GOOS == "darwin" && state.Settings.TunEnabled {
		if err := network.CheckDarwinTUNConflict(); err != nil {
			a.runner.AddLog("warn", "guard", err.Error())
			return fmt.Errorf("%w: %w", errTUNPreflight, err)
		}
	}
	isAdmin := network.IsAdmin()
	useHelper := false
	if state.Settings.TunEnabled && !isAdmin {
		if installed, ready := a.probeHelperStatus(true); installed && !ready && repair == nil {
			if err := a.InstallTunHelper(); err != nil {
				return err
			}
		}
		if _, helperOK := a.probeHelperStatus(false); helperOK {
			useHelper = true
		} else {
			msg := "TUN 全局接管需要管理员权限，或安装一次「TUN 后台护航服务」即可使用内置内核"
			a.setError(msg)
			return errors.New(msg)
		}
	}

	// Serialize core replacement with final shutdown. Never wait for user
	// confirmation under this lock, and do not start a new core after Quit.
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	a.mu.RLock()
	quitting := a.quitting
	staleRepair := repair != nil && a.tunRoute != repair
	a.mu.RUnlock()
	if staleRepair {
		return nil
	}
	if quitting {
		return errors.New("应用正在退出")
	}

	// Stop current managed process & clean any orphaned ElevenBox sing-box before checking ports
	if err := a.guard.DisableSystemProxy(); err != nil {
		a.recordProxy(err)
		return fmt.Errorf("恢复系统代理失败: %w", err)
	}
	a.mu.Lock()
	a.proxyError = ""
	a.clearActiveLocked()
	a.systemProxyOn = false
	a.tunActive = false
	a.mu.Unlock()
	tray.SetConnected(false)
	if err := a.runner.Stop(); err != nil {
		return err
	}
	a.runner.CleanupOrphans(state.Settings.CorePath)

	// Auto-fallback to nearby free port if another third-party app is occupying MixedPort or ClashAPIPort
	effectiveState := state
	if !isLocalPortFreeWithRetry(effectiveState.Settings.MixedPort) {
		if alt := findNearbyFreePort(effectiveState.Settings.MixedPort + 1); alt > 0 {
			a.runner.AddLog("warn", "guard", fmt.Sprintf("混合端口 %d 暂被占用，已自动避让到端口 %d", effectiveState.Settings.MixedPort, alt))
			effectiveState.Settings.MixedPort = alt
		}
	}
	if effectiveState.Settings.ClashAPIPort > 0 && (effectiveState.Settings.ClashAPIPort == effectiveState.Settings.MixedPort || !isLocalPortFreeWithRetry(effectiveState.Settings.ClashAPIPort)) {
		if alt := findNearbyFreePort(effectiveState.Settings.ClashAPIPort+1, effectiveState.Settings.MixedPort); alt > 0 {
			a.runner.AddLog("warn", "guard", fmt.Sprintf("Clash API 端口 %d 暂被占用或与混合端口冲突，已自动避让到端口 %d", effectiveState.Settings.ClashAPIPort, alt))
			effectiveState.Settings.ClashAPIPort = alt
		}
	}

	clashSecret, err := generateSessionSecret()
	if err != nil {
		return err
	}
	var helperRequest *helper.StartRequest
	if useHelper {
		effectiveState.Settings.CorePath = ""
		helperRequest = &helper.StartRequest{Selected: selectedNode.ID, Nodes: effectiveState.Nodes, Settings: effectiveState.Settings, Routing: effectiveState.Routing, Secret: clashSecret}
	}
	geositeCN, geoipCN := core.EnsureRuleSets(a.store.BaseDir())
	compileOpts := config.CompileOptions{
		RuleSets: config.RuleSetPaths{
			GeositeCN: geositeCN,
			GeoipCN:   geoipCN,
		},
		ClashAPISecret: clashSecret,
	}
	compileConfig := func(forceIPv4Only bool) ([]byte, error) {
		opts := compileOpts
		opts.ForceTunIPv4Only = forceIPv4Only
		return config.CompileSingBoxWithOptions(effectiveState, selectedNode, opts)
	}
	compiledJSON, err := compileConfig(false)
	if err != nil {
		a.setError(err.Error())
		return err
	}

	loadedTags := collectOutboundTags(selectedNode, effectiveState.Nodes)
	loadedTags = append(loadedTags, collectSceneTags(effectiveState)...)
	a.runner.AddLog("info", "app", fmt.Sprintf("正在连接节点：%s (%s, TUN: %v, 免提权服务: %v)", selectedNode.Name, strings.ToUpper(selectedNode.Protocol), effectiveState.Settings.TunEnabled, useHelper))
	startCore := func(forceIPv4Only bool) error {
		cfg := compiledJSON
		if forceIPv4Only {
			var compileErr error
			cfg, compileErr = compileConfig(true)
			if compileErr != nil {
				return compileErr
			}
		}
		return a.runner.StartWithOptions(core.StartOptions{
			CorePath:       effectiveState.Settings.CorePath,
			ConfigJSON:     cfg,
			ClashAPIPort:   effectiveState.Settings.ClashAPIPort,
			ClashAPISecret: clashSecret,
			IsTun:          effectiveState.Settings.TunEnabled,
			HelperRequest:  helperRequest,
			LoadedNodeTags: loadedTags,
		})
	}
	start := func() error {
		if effectiveState.Settings.TunEnabled && !useHelper && effectiveState.Settings.ResolvedIPv6Mode() != model.IPv6ModeOff {
			return config.RetryTUNStart(startCore, func(msg string) {
				a.runner.AddLog("warn", "guard", msg)
			})
		}
		return startCore(false)
	}
	var tunRoute *network.TUNRoute
	var startErr error
	if runtime.GOOS == "darwin" && effectiveState.Settings.TunEnabled {
		tunRoute, startErr = network.StartDarwinTUN(start, a.runner.Stop, func(msg string) {
			a.runner.AddLog("warn", "guard", msg)
		})
		if tunRoute != nil {
			a.runner.AddLog("info", "guard", "已确认 macOS 公网 IPv4 路由由 TUN 接管："+tunRoute.Name)
		}
	} else {
		startErr = start()
	}
	if startErr != nil {
		a.setError(startErr.Error())
		return startErr
	}

	sysProxyOn := false
	if effectiveState.Settings.SystemProxy && !effectiveState.Settings.TunEnabled {
		if err := a.guard.EnableSystemProxy(effectiveState.Settings.MixedPort); err != nil {
			a.recordProxy(err)
			_ = a.runner.Stop()
			msg := fmt.Sprintf("启用系统代理失败: %v", err)
			a.mu.Lock()
			a.lastError = ""
			a.mu.Unlock()
			a.runner.AddLog("error", "guard", msg)
			return errors.New(msg)
		} else {
			sysProxyOn = true
			a.runner.AddLog("info", "guard", fmt.Sprintf("系统代理已指向 127.0.0.1:%d", effectiveState.Settings.MixedPort))
		}
	} else {
		// Ensure ElevenBox's own stale system proxy is cleared when running in TUN or local-only mode without touching third-party proxies.
		_, restoreErr := a.guard.DisableSystemProxySafe()
		a.recordProxy(restoreErr)
	}

	// Anti-disconnect health self-check (with retry for TUN route settle window)
	healthStatus := "healthy"
	if effectiveState.Settings.AutoHealthCheck {
		a.runner.AddLog("info", "guard", "正在执行防断网连通性自检...")
		var checkErr error
		attempts := 1
		if effectiveState.Settings.TunEnabled {
			attempts = 2
		}
		for i := 0; i < attempts; i++ {
			checkErr = a.guard.CheckConnectivity(effectiveState.Settings.MixedPort, tunRoute != nil)
			if checkErr == nil {
				break
			}
			if i+1 < attempts {
				time.Sleep(600 * time.Millisecond)
			}
		}
		if checkErr != nil {
			if state.Settings.AutoRollback {
				a.runner.AddLog("error", "guard", fmt.Sprintf("连通性自检失败，自动回滚网络配置：%v", checkErr))
				if sysProxyOn {
					_, restoreErr := a.guard.DisableSystemProxySafe()
					a.recordProxy(restoreErr)
				}
				_ = a.runner.Stop()
				a.mu.Lock()
				a.systemProxyOn = false
				a.tunActive = false
				a.healthStatus = "rolled_back"
				a.lastError = "节点连通性自检失败，已自动回滚以防止断网。请切换节点或检查网络。"
				a.mu.Unlock()
				return errors.New(a.lastError)
			}
			healthStatus = "degraded"
			a.runner.AddLog("warn", "guard", fmt.Sprintf("连通性自检异常（未开启自动回滚）：%v", checkErr))
		} else {
			a.runner.AddLog("info", "guard", "连通性自检通过，网络连接正常")
		}
	}

	a.mu.Lock()
	a.systemProxyOn = sysProxyOn
	a.tunActive = state.Settings.TunEnabled
	a.tunRoute = tunRoute
	a.activeMixedPort = effectiveState.Settings.MixedPort
	a.activeNode = selectedNode.ID
	a.tunError = ""
	a.healthStatus = healthStatus
	a.lastError = ""
	a.mu.Unlock()
	tray.SetConnected(true)

	return nil
}

// Disconnect stops sing-box and restores OS system proxy cleanly.
func (a *App) Disconnect() error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	tray.SetConnected(false)
	a.store.Flush()
	a.mu.Lock()
	wasSysProxy := a.systemProxyOn
	a.systemProxyOn = false
	a.tunActive = false
	a.clearActiveLocked()
	a.healthStatus = "idle"
	a.mu.Unlock()

	if wasSysProxy {
		cleared, err := a.guard.DisableSystemProxySafe()
		a.recordProxy(err)
		if err != nil {
			a.runner.AddLog("warn", "guard", fmt.Sprintf("关闭系统代理时提示: %v", err))
		} else if cleared {
			a.runner.AddLog("info", "guard", "已恢复连接前的系统代理设置")
		} else {
			a.runner.AddLog("info", "guard", "检测到系统代理已被外部接管，已保留外部配置未做覆盖")
		}
	}

	return a.runner.Stop()
}

// ImportContent imports a remote subscription URL or pasted share links / Clash YAML.
func (a *App) ImportContent(name string, content string) (int, error) {
	return a.importContent(name, content, false)
}

func (a *App) importContent(name, content string, fromLink bool) (int, error) {
	count, _, err := a.importContentDetailed(name, content, fromLink)
	return count, err
}

func (a *App) importContentDetailed(name, content string, fromLink bool) (int, int, error) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return 0, 0, errors.New("请输入订阅链接或节点分享内容")
	}

	isRemote := strings.HasPrefix(strings.ToLower(trimmed), "http://") || strings.HasPrefix(strings.ToLower(trimmed), "https://")
	subURL := ""
	if isRemote {
		subURL = trimmed
	}

	// Reuse existing subscription ID if the exact same remote URL is re-imported
	existingState := a.store.GetState()
	subID := fmt.Sprintf("sub-%d", time.Now().UnixMilli())
	existingName := ""
	if subURL != "" {
		for _, sub := range existingState.Subscriptions {
			if strings.EqualFold(strings.TrimSpace(sub.URL), subURL) {
				if fromLink {
					return 0, 0, errors.New("重复订阅")
				}
				subID = sub.ID
				existingName = sub.Name
				break
			}
		}
	}

	var nodes []model.Node
	var usage *subscription.SubscriptionUsage
	var err error
	if isRemote {
		res, fetchErr := subscription.FetchAndParseWithMeta(trimmed, subID)
		nodes = res.Nodes
		usage = res.Usage
		err = fetchErr
	} else {
		nodes, err = subscription.ParseContent(trimmed, subID)
	}
	if err != nil {
		return 0, 0, err
	}

	groupName := strings.TrimSpace(name)
	if groupName == "" {
		if existingName != "" {
			groupName = existingName
		} else if isRemote {
			groupName = "远程订阅"
		} else {
			groupName = "手动导入"
		}
	}

	// Preserve existing Pinned state & metrics across subscription refreshes
	prevMeta := make(map[string]model.Node, len(existingState.Nodes))
	for _, old := range existingState.Nodes {
		prevMeta[old.ID] = old
	}
	for i := range nodes {
		nodes[i].SubscriptionID = subID
		nodes[i].GroupName = groupName
		if old, ok := prevMeta[nodes[i].ID]; ok {
			nodes[i].Pinned = old.Pinned
			if nodes[i].LatencyMs == 0 {
				nodes[i].LatencyMs = old.LatencyMs
			}
			if nodes[i].SpeedBps == 0 {
				nodes[i].SpeedBps = old.SpeedBps
			}
		}
	}

	var unmatched int
	err = a.store.Update(func(s *model.AppState) {
		// Update or append group/subscription entry (for both remote subscriptions and manual named imports)
		updatedSub := false
		for i := range s.Subscriptions {
			if s.Subscriptions[i].ID == subID {
				s.Subscriptions[i].Name = groupName
				s.Subscriptions[i].UpdatedAt = time.Now()
				s.Subscriptions[i].NodeCount = len(nodes)
				if usage != nil {
					s.Subscriptions[i].UsedUpload = usage.Upload
					s.Subscriptions[i].UsedDownload = usage.Download
					s.Subscriptions[i].TotalTraffic = usage.Total
					s.Subscriptions[i].ExpireAt = usage.Expire
				}
				updatedSub = true
				break
			}
		}
		if !updatedSub {
			newSub := model.Subscription{
				ID:        subID,
				Name:      groupName,
				URL:       subURL,
				UpdatedAt: time.Now(),
				NodeCount: len(nodes),
			}
			if usage != nil {
				newSub.UsedUpload = usage.Upload
				newSub.UsedDownload = usage.Download
				newSub.TotalTraffic = usage.Total
				newSub.ExpireAt = usage.Expire
			}
			s.Subscriptions = append(s.Subscriptions, newSub)
		}

		// Replace old nodes of the same subscription cleanly, keep other groups intact
		kept := make([]model.Node, 0, len(s.Nodes)+len(nodes))
		existingIdx := make(map[string]int, len(s.Nodes))
		for _, n := range s.Nodes {
			if subURL != "" && n.SubscriptionID == subID {
				continue
			}
			existingIdx[n.ID] = len(kept)
			kept = append(kept, n)
		}
		for _, n := range nodes {
			if idx, ok := existingIdx[n.ID]; ok {
				kept[idx] = n
			} else {
				existingIdx[n.ID] = len(kept)
				kept = append(kept, n)
			}
		}
		s.Nodes = kept
		unmatched = countUnmatchedOverrides(s, subID)

		// Sync group name into historical traffic buckets when re-importing an existing subscription with a new name
		for i := range s.TrafficHistory {
			if bucket, ok := s.TrafficHistory[i].ByGroup[subID]; ok {
				bucket.GroupName = groupName
				s.TrafficHistory[i].ByGroup[subID] = bucket
			}
		}

		if s.SelectedNodeID == "" && len(s.Nodes) > 0 {
			s.SelectedNodeID = s.Nodes[0].ID
		}
		config.RebindServiceRoutes(s)
	})
	if err != nil {
		return 0, 0, err
	}

	a.runner.AddLog("info", "sub", fmt.Sprintf("成功导入 %d 个节点到分组「%s」", len(nodes), groupName))
	return len(nodes), unmatched, nil
}

// RefreshSubscription re-fetches a remote subscription group and updates its nodes.
func (a *App) RefreshSubscription(subID string) (int, error) {
	res, err := a.RefreshSubscriptionDetailed(subID)
	return res.Count, err
}

// SubscriptionRefreshResult reports refresh count plus retained unmatched override entries.
type SubscriptionRefreshResult struct {
	Count                  int `json:"count"`
	UnmatchedOverrideCount int `json:"unmatchedOverrideCount"`
}

// RefreshSubscriptionDetailed re-fetches a remote subscription group, replays matching node
// overrides by (subscriptionId, baseNodeId), and reports orphaned override entries instead of
// silently dropping them.
func (a *App) RefreshSubscriptionDetailed(subID string) (SubscriptionRefreshResult, error) {
	state := a.store.GetState()
	var target *model.Subscription
	for i := range state.Subscriptions {
		if state.Subscriptions[i].ID == subID {
			cp := state.Subscriptions[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return SubscriptionRefreshResult{}, errors.New("未找到该订阅分组")
	}
	if strings.TrimSpace(target.URL) == "" {
		return SubscriptionRefreshResult{}, errors.New("该分组为本地手动导入，无远程订阅地址可刷新")
	}
	count, unmatched, err := a.importContentDetailed(target.Name, target.URL, false)
	if err != nil {
		return SubscriptionRefreshResult{}, err
	}
	if unmatched > 0 {
		a.runner.AddLog("warn", "sub", fmt.Sprintf("订阅「%s」刷新后保留 %d 条未匹配的自定义节点覆写（原节点可能已改名或变更地址）", target.Name, unmatched))
	}
	return SubscriptionRefreshResult{Count: count, UnmatchedOverrideCount: unmatched}, nil
}

// RefreshAllSubscriptions refreshes every saved remote subscription group.
func (a *App) RefreshAllSubscriptions() (int, error) {
	res, err := a.RefreshAllSubscriptionsDetailed()
	return res.Count, err
}

// SubscriptionRefreshAllResult reports batch refresh outcome and retained unmatched overrides.
type SubscriptionRefreshAllResult struct {
	Count                  int      `json:"count"`
	Failures               []string `json:"failures"`
	UnmatchedOverrideCount int      `json:"unmatchedOverrideCount"`
}

// RefreshAllSubscriptionsDetailed refreshes every saved remote subscription group and reports
// per-group failures plus the aggregate count of unmatched retained override entries.
func (a *App) RefreshAllSubscriptionsDetailed() (SubscriptionRefreshAllResult, error) {
	state := a.store.GetState()
	total := 0
	refreshed := 0
	unmatched := 0
	var lastErr error
	failures := make([]string, 0)
	for _, sub := range state.Subscriptions {
		if strings.TrimSpace(sub.URL) == "" {
			continue
		}
		cnt, orphanCount, err := a.importContentDetailed(sub.Name, sub.URL, false)
		if err != nil {
			lastErr = err
			failures = append(failures, fmt.Sprintf("刷新订阅「%s」失败: %v", sub.Name, err))
			a.runner.AddLog("warn", "sub", fmt.Sprintf("刷新订阅「%s」失败: %v", sub.Name, err))
			continue
		}
		total += cnt
		refreshed++
		unmatched += orphanCount
		if orphanCount > 0 {
			a.runner.AddLog("warn", "sub", fmt.Sprintf("订阅「%s」刷新后保留 %d 条未匹配的自定义节点覆写", sub.Name, orphanCount))
		}
	}
	if refreshed == 0 {
		if lastErr != nil {
			return SubscriptionRefreshAllResult{}, lastErr
		}
		return SubscriptionRefreshAllResult{}, errors.New("当前没有可刷新的远程订阅链接")
	}
	return SubscriptionRefreshAllResult{Count: total, Failures: failures, UnmatchedOverrideCount: unmatched}, nil
}

// TogglePinNode toggles the favorite/pinned flag on a node so it stays at the top of the list.
func (a *App) TogglePinNode(nodeID string) error {
	return a.store.Update(func(s *model.AppState) {
		for i := range s.Nodes {
			if s.Nodes[i].ID == nodeID {
				s.Nodes[i].Pinned = !s.Nodes[i].Pinned
				break
			}
		}
	})
}

// QuickAddRule adds or updates a whitelist/blacklist/block rule directly from the live monitor panel.
func (a *App) QuickAddRule(rawHost string, action string) error {
	act := model.RuleAction(action)
	if act != model.RuleActionDirect && act != model.RuleActionProxy && act != model.RuleActionBlock {
		return errors.New("无效的规则动作")
	}

	host := config.SanitizeRuleValue(model.RuleMatchDomainExact, rawHost)
	if host == "" {
		return errors.New("无效的目标主机或 IP")
	}

	matchType := model.RuleMatchDomainSuffix
	val := host
	if ip := net.ParseIP(host); ip != nil {
		matchType = model.RuleMatchIPCIDR
		if ip.To4() != nil {
			val = host + "/32"
		} else {
			val = host + "/128"
		}
	}

	if err := a.store.Update(func(s *model.AppState) {
		for i := range s.Routing.CustomRules {
			r := &s.Routing.CustomRules[i]
			if r.MatchType == matchType && strings.EqualFold(r.Value, val) {
				r.Action = act
				r.Enabled = true
				return
			}
		}
		newRule := model.RoutingRule{
			ID:        fmt.Sprintf("rule-%d", time.Now().UnixMilli()),
			Enabled:   true,
			MatchType: matchType,
			Value:     val,
			Action:    act,
			Note:      "实时诊断快捷添加",
		}
		s.Routing.CustomRules = append([]model.RoutingRule{newRule}, s.Routing.CustomRules...)
	}); err != nil {
		return err
	}

	label := "白名单直连"
	if act == model.RuleActionProxy {
		label = "黑名单代理"
	} else if act == model.RuleActionBlock {
		label = "屏蔽拦截"
	}
	a.runner.AddLog("info", "routing", fmt.Sprintf("快捷规则已生效：%s -> %s", val, label))

	if a.runner.IsRunning() {
		return a.Connect()
	}
	return nil
}

// GetLocalLANIP returns the preferred private IPv4 address of this machine for LAN proxy sharing.
func (a *App) GetLocalLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	fallback := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lowerName := strings.ToLower(iface.Name)
		if strings.Contains(lowerName, "tun") || strings.Contains(lowerName, "eb-tun") || strings.Contains(lowerName, "vethernet") || strings.Contains(lowerName, "vmware") || strings.Contains(lowerName, "virtual") || strings.Contains(lowerName, "wsl") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip4.String()
			// Exclude ElevenBox's own TUN subnet (172.23.x.x)
			if strings.HasPrefix(ipStr, "172.23.") {
				continue
			}
			if strings.HasPrefix(ipStr, "192.168.") {
				return ipStr
			}
			if fallback == "" && (strings.HasPrefix(ipStr, "10.") || strings.HasPrefix(ipStr, "172.")) {
				fallback = ipStr
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

func (a *App) autoRefreshStaleSubscriptions() {
	state := a.store.GetState()
	now := time.Now()
	for _, sub := range state.Subscriptions {
		if strings.TrimSpace(sub.URL) == "" {
			continue
		}
		if !sub.UpdatedAt.IsZero() && now.Sub(sub.UpdatedAt) < 24*time.Hour {
			continue
		}
		if cnt, err := a.ImportContent(sub.Name, sub.URL); err == nil {
			a.runner.AddLog("info", "sub", fmt.Sprintf("后台自动刷新订阅「%s」成功（%d 个节点）", sub.Name, cnt))
		}
	}
}

func (a *App) checkTUNSession(expected *network.TUNRoute, repair bool) bool {
	current, err := network.WaitDarwinTUNRoute()
	if err == nil && *current != *expected {
		err = errors.New("TUN 路由接口已更换，请重新连接")
	}
	a.mu.Lock()
	if a.tunRoute != expected || a.connecting || a.quitting {
		a.mu.Unlock()
		return false
	}
	if err == nil {
		if !a.tunActive {
			a.tunActive = true
			a.tunError = ""
			a.healthStatus = "healthy"
		}
		a.mu.Unlock()
		return true
	}
	a.tunActive = false
	a.tunError = err.Error()
	a.healthStatus = "degraded"
	a.mu.Unlock()
	a.runner.AddLog("warn", "guard", err.Error())
	if repair && !errors.Is(err, network.ErrOtherTunnel) {
		a.runner.AddLog("warn", "guard", "TUN 路由失效，正在用当前节点重建连接")
		if err := a.connectSession(false, expected); err != nil {
			a.runner.AddLog("warn", "guard", "TUN 重连失败："+err.Error())
		}
	}
	return false
}

func (a *App) runFailoverWatchdog() {
	ticker := time.NewTicker(45 * time.Second)
	defer ticker.Stop()
	consecutiveFails := 0

	for range ticker.C {
		a.mu.RLock()
		quitting := a.quitting
		connecting := a.connecting
		tunRoute := a.tunRoute
		a.mu.RUnlock()
		if quitting {
			return
		}
		if connecting || !a.runner.IsRunning() {
			consecutiveFails = 0
			continue
		}

		state := a.store.GetState()
		if tunRoute != nil && !a.checkTUNSession(tunRoute, state.Settings.AutoFailover) {
			consecutiveFails = 0
			continue
		}
		if !state.Settings.AutoFailover || state.Routing.Mode == model.RoutingModeDirect {
			consecutiveFails = 0
			continue
		}

		port := a.activeLocalProxyPort()
		if port <= 0 {
			continue
		}

		if err := a.guard.CheckConnectivity(port, tunRoute != nil); err == nil {
			consecutiveFails = 0
			a.mu.Lock()
			if a.healthStatus == "degraded" {
				a.healthStatus = "healthy"
			}
			a.mu.Unlock()
			continue
		}

		consecutiveFails++
		a.mu.Lock()
		a.healthStatus = "degraded"
		a.mu.Unlock()

		if consecutiveFails == 1 {
			a.runner.AddLog("warn", "guard", "后台保活检测发现当前节点连通异常，将在下个周期复检并自动故障转移")
			continue
		}

		// 2 consecutive failures -> try failover to fastest reachable backup node
		if len(state.Nodes) <= 1 {
			continue
		}
		a.runner.AddLog("warn", "guard", "当前节点持续不可用，正在自动探测最快备用节点进行故障转移...")

		var sameGroup []model.Node
		var others []model.Node
		activeNode, _ := findNodeByID(state.Nodes, state.SelectedNodeID)
		for _, n := range state.Nodes {
			if n.ID == state.SelectedNodeID {
				continue
			}
			if activeNode.SubscriptionID != "" && n.SubscriptionID == activeNode.SubscriptionID {
				sameGroup = append(sameGroup, n)
			} else {
				others = append(others, n)
			}
		}

		corePath, installed := a.runner.ResolveCorePath(state.Settings.CorePath)
		if !a.batchMu.TryLock() {
			continue
		}
		candidates := sameGroup
		if len(candidates) == 0 {
			candidates = others
		}
		var tested []model.Node
		if installed {
			tested = speedtest.TestLatencyFast(corePath, filepath.Join(a.store.BaseDir(), "tmp"), candidates)
		} else {
			tested = speedtest.TestAll(candidates)
		}
		bestID := speedtest.PickBestNode(tested)
		if bestID == "" && len(others) > 0 && len(sameGroup) > 0 {
			if installed {
				tested = speedtest.TestLatencyFast(corePath, filepath.Join(a.store.BaseDir(), "tmp"), others)
			} else {
				tested = speedtest.TestAll(others)
			}
			bestID = speedtest.PickBestNode(tested)
		}

		a.batchMu.Unlock()
		if bestID != "" {
			_ = a.store.Update(func(s *model.AppState) {
				mergeNodeMetrics(s.Nodes, tested)
			})
			if !a.runner.IsRunning() {
				consecutiveFails = 0
				continue
			}
			if err := a.SelectNode(bestID); err == nil {
				nextNode, _ := findNodeByID(a.store.GetState().Nodes, bestID)
				a.runner.AddLog("info", "guard", fmt.Sprintf("故障转移成功，已自动切换至节点：%s", nextNode.Name))
				consecutiveFails = 0
			}
		} else {
			a.runner.AddLog("warn", "guard", "自动故障转移暂未发现可用备用节点，将继续保活重试")
		}
	}
}

// RenameSubscription updates the display name of a group, all its nodes, and all historical traffic buckets.
func (a *App) RenameSubscription(subID string, newName string) error {
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return errors.New("分组备注不能为空")
	}
	return a.store.Update(func(s *model.AppState) {
		for i := range s.Subscriptions {
			if s.Subscriptions[i].ID == subID {
				s.Subscriptions[i].Name = trimmed
				break
			}
		}
		for i := range s.Nodes {
			if s.Nodes[i].SubscriptionID == subID {
				s.Nodes[i].GroupName = trimmed
			}
		}
		for i := range s.TrafficHistory {
			if bucket, ok := s.TrafficHistory[i].ByGroup[subID]; ok {
				bucket.GroupName = trimmed
				s.TrafficHistory[i].ByGroup[subID] = bucket
			}
		}
	})
}

// UpdateSubscription updates a subscription group's display name and optional remote subscription URL.
func (a *App) UpdateSubscription(subID string, newName string, newURL string) error {
	trimmedName := strings.TrimSpace(newName)
	if trimmedName == "" {
		return errors.New("分组备注不能为空")
	}
	trimmedURL := strings.TrimSpace(newURL)
	if trimmedURL != "" {
		lower := strings.ToLower(trimmedURL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return errors.New("远程订阅链接必须以 http:// 或 https:// 开头")
		}
	}

	found := false
	err := a.store.Update(func(s *model.AppState) {
		for i := range s.Subscriptions {
			if s.Subscriptions[i].ID == subID {
				s.Subscriptions[i].Name = trimmedName
				s.Subscriptions[i].URL = trimmedURL
				found = true
				break
			}
		}
		if !found {
			return
		}
		for i := range s.Nodes {
			if s.Nodes[i].SubscriptionID == subID {
				s.Nodes[i].GroupName = trimmedName
			}
		}
		for i := range s.TrafficHistory {
			if bucket, ok := s.TrafficHistory[i].ByGroup[subID]; ok {
				bucket.GroupName = trimmedName
				s.TrafficHistory[i].ByGroup[subID] = bucket
			}
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return errors.New("未找到该订阅分组")
	}
	return nil
}

// DeleteSubscription removes a group and all nodes belonging to it.
func (a *App) DeleteSubscription(subID string) error {
	return a.store.Update(func(s *model.AppState) {
		subs := make([]model.Subscription, 0, len(s.Subscriptions))
		for _, sub := range s.Subscriptions {
			if sub.ID != subID {
				subs = append(subs, sub)
			}
		}
		s.Subscriptions = subs

		kept := make([]model.Node, 0, len(s.Nodes))
		selectedStillExists := false
		var removedNodeIDs []string
		for _, n := range s.Nodes {
			if n.SubscriptionID == subID {
				removedNodeIDs = append(removedNodeIDs, n.ID)
				continue
			}
			if n.ID == s.SelectedNodeID {
				selectedStillExists = true
			}
			kept = append(kept, n)
		}
		s.Nodes = kept
		removeSubscriptionOverrides(s, subID, removedNodeIDs)
		if !selectedStillExists {
			if len(kept) > 0 {
				s.SelectedNodeID = kept[0].ID
			} else {
				s.SelectedNodeID = ""
			}
		}
		config.RebindServiceRoutes(s)
	})
}

// SelectNode changes the active node and hot-switches via Clash API when possible (zero downtime).
func (a *App) SelectNode(nodeID string) error {
	if err := a.store.Update(func(s *model.AppState) {
		s.SelectedNodeID = nodeID
	}); err != nil {
		return err
	}
	if a.runner.IsRunning() {
		tag := config.NodeOutboundTag(nodeID)
		if a.runner.HasLoadedNodeTag(tag) {
			if err := a.runner.SwitchProxy("proxy", tag); err == nil {
				a.mu.Lock()
				if a.activeNode != nodeID {
					a.exit.invalidate()
				}
				a.activeNode = nodeID
				a.mu.Unlock()
				node, _ := findNodeByID(a.store.GetState().Nodes, nodeID)
				name := node.Name
				if name == "" {
					name = nodeID
				}
				a.runner.AddLog("info", "app", fmt.Sprintf("已无感热切换节点：%s（不断流）", name))
				return nil
			}
		}
		return a.Connect()
	}
	return nil
}

// DeleteNode removes a node from storage.
func (a *App) DeleteNode(nodeID string) error {
	return a.store.Update(func(s *model.AppState) {
		subID := ""
		for _, n := range s.Nodes {
			if n.ID == nodeID {
				subID = n.SubscriptionID
				break
			}
		}
		filtered := make([]model.Node, 0, len(s.Nodes))
		for _, n := range s.Nodes {
			if n.ID != nodeID {
				filtered = append(filtered, n)
			}
		}
		s.Nodes = filtered
		removeNodeOverride(s, subID, nodeID)
		if s.SelectedNodeID == nodeID {
			if len(filtered) > 0 {
				s.SelectedNodeID = filtered[0].ID
			} else {
				s.SelectedNodeID = ""
			}
		}
		config.RebindServiceRoutes(s)
	})
}

// TestLatencyAll runs a 1-2s concurrent real-proxy latency test for all nodes.
func (a *App) TestLatencyAll() ([]model.Node, error) {
	return a.TestLatencyGroup("all")
}

// TestLatencyGroup tests real proxy latency for either all nodes ("all"/"") or a specific group ID.
func (a *App) TestLatencyGroup(id string) ([]model.Node, error) {
	return a.runBatch(id, "latency", false)
}
func (a *App) TestAllNodes() ([]model.Node, error)            { return a.TestSpeedGroup("all") }
func (a *App) TestSpeedGroup(id string) ([]model.Node, error) { return a.runBatch(id, "speed", false) }

func filterNodesByGroup(nodes []model.Node, subID string) []model.Node {
	if subID == "" || subID == "all" {
		out := make([]model.Node, len(nodes))
		copy(out, nodes)
		return out
	}
	out := make([]model.Node, 0, len(nodes))
	for _, n := range nodes {
		if n.SubscriptionID == subID {
			out = append(out, n)
		}
	}
	return out
}

func mergeNodeMetrics(all []model.Node, tested []model.Node) {
	byID := make(map[string]model.Node, len(tested))
	for _, t := range tested {
		byID[t.ID] = t
	}
	for i := range all {
		if t, ok := byID[all[i].ID]; ok {
			all[i].LatencyMs = t.LatencyMs
			all[i].SpeedBps = t.SpeedBps
		}
	}
}

// TestNode tests both latency and real download bandwidth for a single node.
func (a *App) TestNode(nodeID string) (model.Node, error) {
	state := a.store.GetState()
	target, ok := findNodeByID(state.Nodes, nodeID)
	if !ok {
		return model.Node{}, errors.New("未找到该节点")
	}
	corePath, installed := a.runner.ResolveCorePath(state.Settings.CorePath)
	var tested model.Node
	if installed {
		tested = speedtest.TestSingleNode(corePath, filepath.Join(a.store.BaseDir(), "tmp"), target)
	} else {
		target.LatencyMs = speedtest.MeasureNode(target)
		tested = target
	}
	err := a.store.Update(func(s *model.AppState) {
		applyTestedNodeMetrics(s, nodeID, tested)
	})
	return tested, err
}

var errTUNPreflight = errors.New("TUN 启动前检查未完成")

// SetProxyTakeoverMode switches cleanly between mutually exclusive proxy modes: "system", "tun", or "local".
// When switching to "tun" without admin rights or an active Helper service, it automatically installs the
// background Helper service with a single OS authorization prompt so the GUI never needs to restart as admin.
func (a *App) SetProxyTakeoverMode(mode string) error {
	previous := a.store.GetState().Settings
	switch mode {
	case "system":
		err := a.store.Update(func(s *model.AppState) {
			s.Settings.SystemProxy = true
			s.Settings.TunEnabled = false
		})
		if err != nil {
			return err
		}
	case "tun":
		if !a.canUseTun() {
			if err := a.InstallTunHelper(); err != nil {
				return fmt.Errorf("未完成 TUN 后台护航服务授权: %w", err)
			}
		}
		err := a.store.Update(func(s *model.AppState) {
			s.Settings.SystemProxy = false
			s.Settings.TunEnabled = true
		})
		if err != nil {
			return err
		}
	case "local":
		err := a.store.Update(func(s *model.AppState) {
			s.Settings.SystemProxy = false
			s.Settings.TunEnabled = false
		})
		if err != nil {
			return err
		}
	default:
		return errors.New("不支持的代理接管模式")
	}

	if a.runner.IsRunning() {
		err := a.Connect()
		if errors.Is(err, errTUNPreflight) {
			rollback := a.store.Update(func(s *model.AppState) {
				s.Settings.SystemProxy = previous.SystemProxy
				s.Settings.TunEnabled = previous.TunEnabled
			})
			return errors.Join(err, rollback)
		}
		return err
	}
	return nil
}

// InstallTunHelper prompts OS authorization once to install the privileged background TUN Helper service.
func (a *App) InstallTunHelper() (result error) {
	defer func() { a.recordTun(result) }()
	if a.runner.IsRunning() && a.store.GetState().Settings.TunEnabled {
		if err := a.Disconnect(); err != nil {
			return err
		}
	}
	a.runner.AddLog("info", "helper", "正在安装并启动 TUN 免提权后台护航服务...")
	if err := helper.InstallElevated(); err != nil {
		a.invalidateHelperProbe()
		return fmt.Errorf("安装 TUN 后台服务失败（可能取消了系统授权）: %w", err)
	}
	a.invalidateHelperProbe()
	_, running := a.probeHelperStatus(true)
	if !running {
		return errors.New("TUN 后台服务已安装但暂未响应，请稍后重试或以管理员重启")
	}
	a.runner.AddLog("info", "helper", "TUN 后台护航服务已就绪，后续开启 TUN 与开机自启均无需管理员弹窗")
	return nil
}

// UninstallTunHelper stops any active non-admin TUN session and removes the background TUN Helper service.
func (a *App) UninstallTunHelper() error {
	st := a.store.GetState()
	if !network.IsAdmin() && st.Settings.TunEnabled {
		if a.runner.IsRunning() {
			_ = a.Disconnect()
		}
		_ = a.store.Update(func(s *model.AppState) {
			s.Settings.TunEnabled = false
			s.Settings.SystemProxy = true
		})
	}
	if err := helper.UninstallElevated(); err != nil {
		a.invalidateHelperProbe()
		return fmt.Errorf("卸载 TUN 后台服务失败: %w", err)
	}
	a.invalidateHelperProbe()
	a.runner.AddLog("info", "helper", "TUN 后台护航服务已卸载")
	return nil
}

// RelaunchAsAdmin prompts UAC to restart ElevenBox with administrator rights for TUN mode.
func (a *App) RelaunchAsAdmin() error {
	if a.trayMgr != nil {
		a.trayMgr.Stop()
	}
	_ = a.Disconnect()
	if err := network.RelaunchAsAdmin(); err != nil {
		if a.trayMgr != nil {
			a.trayMgr.Start()
		}
		return fmt.Errorf("提权重启失败（可能取消了管理员授权）: %w", err)
	}
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	a.CancelSpeedTest()
	go func() {
		time.Sleep(150 * time.Millisecond)
		os.Exit(0)
	}()
	return nil
}

// SelectFastestNode picks the best node fast: tests latency first, and also tests real speed when node count <= 6.
func (a *App) SelectFastestNode() (string, error) {
	state := a.store.GetState()
	var tested []model.Node
	var err error
	if len(state.Nodes) <= 6 {
		tested, err = a.runBatch("all", "speed", true)
	} else {
		tested, err = a.runBatch("all", "latency", true)
	}
	if err != nil {
		return "", err
	}
	bestID := speedtest.PickBestNode(tested)
	if bestID == "" {
		return "", errors.New("当前没有可连通的节点")
	}
	if err := a.SelectNode(bestID); err != nil {
		return "", err
	}
	return bestID, nil
}

// SetRoutingMode switches between rule / global / direct presets (hot-switched via Clash API when running).
func (a *App) SetRoutingMode(mode string) error {
	m := model.RoutingMode(mode)
	if m != model.RoutingModeRule && m != model.RoutingModeGlobal && m != model.RoutingModeDirect {
		return errors.New("无效的分流模式")
	}
	if err := a.store.Update(func(s *model.AppState) {
		s.Routing.Mode = m
	}); err != nil {
		return err
	}
	if a.runner.IsRunning() {
		if err := a.runner.SwitchMode(string(m)); err == nil {
			a.runner.AddLog("info", "routing", fmt.Sprintf("已无感热切换分流模式：%s（不断流）", mode))
			return nil
		}
		return a.Connect()
	}
	return nil
}

// UpdateRouting sanitizes and updates routing toggles and custom whitelist/blacklist rules.
func (a *App) UpdateRouting(cfg model.RoutingConfig) error {
	for i := range cfg.CustomRules {
		cfg.CustomRules[i].Value = config.SanitizeRuleValue(cfg.CustomRules[i].MatchType, cfg.CustomRules[i].Value)
	}
	cfg.ServiceRoutes = config.NormalizeServiceRoutes(cfg.ServiceRoutes)
	if err := a.store.Update(func(s *model.AppState) {
		s.Routing = cfg
		config.RebindServiceRoutes(s)
	}); err != nil {
		return err
	}
	if a.runner.IsRunning() {
		return a.Connect()
	}
	return nil
}

// RouteTestResult describes how a domain will be routed under the current configuration.
type RouteTestResult struct {
	Domain      string `json:"domain"`
	Action      string `json:"action"` // direct, proxy, block, unknown
	Reason      string `json:"reason"`
	ServiceID   string `json:"serviceId,omitempty"`
	ServiceName string `json:"serviceName,omitempty"`
	NodeName    string `json:"nodeName,omitempty"`
}

// TestDomainRoute lets the user verify immediately whether a domain hits whitelist, blacklist, or CN direct.
func (a *App) TestDomainRoute(input string) RouteTestResult {
	state := a.store.GetState()
	domain := config.SanitizeRuleValue(model.RuleMatchDomainExact, input)
	sim := config.SimulateDomainRouteWithNodes(state.Routing, state.Nodes, state.SelectedNodeID, input)
	return RouteTestResult{
		Domain:      domain,
		Action:      sim.Action,
		Reason:      sim.Reason,
		ServiceID:   sim.ServiceID,
		ServiceName: sim.ServiceName,
		NodeName:    sim.NodeName,
	}
}

// GetBuiltinCNDomainGroups returns the categorized built-in Chinese direct-connect domain lists for UI inspection.
func (a *App) GetBuiltinCNDomainGroups() []config.BuiltinDomainGroup {
	return config.BuiltinCNDomainGroups
}

// GetBuiltinServicePresets returns the 11 builtin application/service route groups.
func (a *App) GetBuiltinServicePresets() []config.ServicePreset {
	return config.BuiltinServicePresets
}

// SetServiceRouteNode binds a service route to a node, or to the default proxy when nodeID is empty.
// If the running core already has scene-<serviceId>, it hot-switches that selector; otherwise it reconnects.
func (a *App) SetServiceRouteNode(serviceID, nodeID string) error {
	preset, ok := config.LookupServicePreset(serviceID)
	if !ok {
		return errors.New("未知的专属服务")
	}
	state := a.store.GetState()
	foundRoute := false
	var bound model.Node
	if strings.TrimSpace(nodeID) != "" {
		var exists bool
		bound, exists = findNodeByID(state.Nodes, nodeID)
		if !exists {
			return errors.New("未找到该节点")
		}
	}
	if err := a.store.Update(func(s *model.AppState) {
		for i := range s.Routing.ServiceRoutes {
			if s.Routing.ServiceRoutes[i].ServiceID != preset.ID {
				continue
			}
			foundRoute = true
			s.Routing.ServiceRoutes[i].NodeID = strings.TrimSpace(nodeID)
			if nodeID == "" {
				s.Routing.ServiceRoutes[i].NodeName = ""
				s.Routing.ServiceRoutes[i].SubscriptionID = ""
			} else {
				s.Routing.ServiceRoutes[i].NodeName = bound.Name
				s.Routing.ServiceRoutes[i].SubscriptionID = bound.SubscriptionID
			}
			break
		}
	}); err != nil {
		return err
	}
	if !foundRoute {
		return errors.New("尚未添加该专属线路")
	}
	if !a.runner.IsRunning() {
		return nil
	}
	sceneTag := config.ServiceSceneTag(preset.ID)
	if a.runner.HasLoadedNodeTag(sceneTag) {
		target := "proxy"
		if nodeID != "" {
			target = config.NodeOutboundTag(nodeID)
		}
		if err := a.runner.SwitchProxy(sceneTag, target); err == nil {
			a.runner.AddLog("info", "routing", fmt.Sprintf("已切换专属线路 %s，并断开该服务旧连接", preset.Name))
			return nil
		} else {
			a.runner.AddLog("error", "routing", fmt.Sprintf("专属线路 %s 热切换失败，将重新连接: %v", preset.Name, err))
		}
	}
	return a.Connect()
}

// ListRunningProcesses returns unique running desktop application process names for process-based routing rules.
func (a *App) ListRunningProcesses() []string {
	return network.ListRunningProcesses()
}

// UpdateSettings persists runtime, tray, autostart, and safety settings.
func (a *App) UpdateSettings(settings model.AppSettings) error {
	prev := a.store.GetState().Settings
	if settings.AutoProbeExitInfo == nil {
		settings.AutoProbeExitInfo = prev.AutoProbeExitInfo
	}
	settings.IPv6Mode = model.NormalizeIPv6Mode(settings.IPv6Mode)

	if prev.AutoStart != settings.AutoStart {
		if err := network.SetAutoStart(settings.AutoStart); err != nil {
			return fmt.Errorf("更新开机自启失败: %w", err)
		}
		a.runner.AddLog("info", "settings", fmt.Sprintf("开机自动启动已设置为: %v", settings.AutoStart))
	}

	if prev.Theme != settings.Theme {
		a.applyWindowTheme(settings.Theme)
	}

	if err := a.store.Update(func(s *model.AppState) {
		settings.Hotkeys = s.Settings.Hotkeys
		if settings.AccentColor == "" {
			settings.AccentColor = s.Settings.AccentColor
		}
		settings.AccentColor = model.NormalizeAccentColor(settings.AccentColor)
		if settings.ReducedMotion == "" {
			settings.ReducedMotion = s.Settings.ReducedMotion
		}
		settings.AssociateClashScheme = s.Settings.AssociateClashScheme
		s.Settings = settings
	}); err != nil {
		return err
	}

	// Only reload running sing-box core if network/core settings changed
	needReload := prev.MixedPort != settings.MixedPort ||
		prev.ClashAPIPort != settings.ClashAPIPort ||
		prev.SystemProxy != settings.SystemProxy ||
		prev.TunEnabled != settings.TunEnabled ||
		prev.TunStack != settings.TunStack ||
		prev.TunStrictRoute != settings.TunStrictRoute ||
		prev.ResolvedIPv6Mode() != settings.ResolvedIPv6Mode() ||
		prev.AllowLAN != settings.AllowLAN ||
		prev.CorePath != settings.CorePath ||
		prev.LogLevel != settings.LogLevel

	if settings.AutoProbeExitInfo != nil && !*settings.AutoProbeExitInfo {
		a.mu.Lock()
		a.exit.invalidate()
		a.mu.Unlock()
	}
	if needReload && a.runner.IsRunning() {
		return a.Connect()
	}
	return nil
}

// EmergencyNetworkRecover stops the core, cleans orphaned core processes, resets OS proxy, and flushes DNS cache.
func (a *App) EmergencyNetworkRecover() model.EmergencyResult {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	tray.SetConnected(false)
	_ = a.runner.Stop()
	a.runner.CleanupOrphans(a.store.GetState().Settings.CorePath)
	a.mu.Lock()
	a.systemProxyOn = false
	a.tunActive = false
	a.healthStatus = "idle"
	a.lastError = ""
	a.clearActiveLocked()
	a.mu.Unlock()
	res := a.guard.EmergencyRecover()
	if a.helperClient != nil && a.helperClient.AuthenticatedReachable() {
		if err := a.helperClient.RecoverDNS(); err != nil {
			res.Actions = append(res.Actions, "Helper 刷新 DNS 失败: "+err.Error())
		} else {
			res.Actions = append(res.Actions, "Helper 已以管理员权限刷新 DNS 缓存")
		}
	}
	if res.Success {
		a.recordProxy(nil)
	} else {
		a.recordProxy(errors.New(res.Message))
	}
	a.runner.AddLog("warn", "guard", "已执行一键网络急救："+res.Message)
	return res
}

// ExportSingBoxPreview compiles the current state into readable sing-box JSON for inspection.
func (a *App) ExportSingBoxPreview() (string, error) {
	state := a.store.GetState()
	node, ok := findNodeByID(state.Nodes, state.SelectedNodeID)
	if !ok {
		if len(state.Nodes) == 0 {
			return "", errors.New("暂无节点可生成配置预览")
		}
		node = state.Nodes[0]
	}
	geositeCN, geoipCN := core.EnsureRuleSets(a.store.BaseDir())
	raw, err := config.CompileSingBoxWithOptions(state, node, config.CompileOptions{
		RuleSets: config.RuleSetPaths{
			GeositeCN: geositeCN,
			GeoipCN:   geoipCN,
		},
		ClashAPISecret: "<session-random-secret>",
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (a *App) GetTrafficBreakdown(rangeKey, groupID string) (storage.TrafficBreakdown, error) {
	return a.store.Breakdown(rangeKey, groupID, time.Now())
}

// GetTrafficHistory reads the latest totals including buffered increments.
func (a *App) GetTrafficHistory() []model.DailyTrafficRecord {
	return a.store.GetState().TrafficHistory
}

// ResetTrafficHistory clears stored daily traffic records.
func (a *App) ResetTrafficHistory() error {
	return a.store.ResetTrafficHistory()
}

// ResetGroupTrafficHistory clears stored traffic statistics for a single group across all days
// and deducts that group's usage from daily totals without affecting other groups.
func (a *App) ResetGroupTrafficHistory(groupID string) error {
	trimmed := strings.TrimSpace(groupID)
	if trimmed == "" {
		return errors.New("分组标识不能为空")
	}
	return a.store.ResetGroupTraffic(trimmed)
}

// GetDataDirInfo returns the currently active and default ElevenBox data directories.
func (a *App) GetDataDirInfo() model.DataDirInfo {
	return a.store.GetDataDirInfo()
}

// OpenDataDir opens the active data storage folder in the OS file explorer.
func (a *App) OpenDataDir() error {
	dir := a.store.BaseDir()
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

// BrowseDataDir opens a native folder picker dialog for choosing a new data directory.
func (a *App) BrowseDataDir() (string, error) {
	if a.ctx == nil {
		return "", errors.New("窗口上下文未就绪")
	}
	return wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:            "选择 ElevenBox 数据存储目录",
		DefaultDirectory: a.store.BaseDir(),
	})
}

// SwitchDataDir switches data storage to a new folder, optionally migrating current data over.
func (a *App) SwitchDataDir(newDir string, migrateData bool) (model.SwitchDataDirResult, error) {
	wasRunning := a.runner.IsRunning()
	if wasRunning {
		_ = a.Disconnect()
	}

	res, err := a.store.SwitchDataDir(newDir, migrateData)
	if err != nil {
		return model.SwitchDataDirResult{}, err
	}

	a.runner.SetBaseDir(res.NewDir)
	_, _ = core.EnsureRuleSets(res.NewDir)
	_, _ = a.runner.ResolveCorePath(a.store.GetState().Settings.CorePath)
	a.runner.AddLog("info", "storage", res.Message)

	if wasRunning && len(a.store.GetState().Nodes) > 0 {
		_ = a.Connect()
	}
	return res, nil
}

// ResetDefaultDataDir switches data storage back to the default ~/.elevenbox folder.
func (a *App) ResetDefaultDataDir(migrateData bool) (model.SwitchDataDirResult, error) {
	info := a.store.GetDataDirInfo()
	return a.SwitchDataDir(info.DefaultDir, migrateData)
}

// GetAppVersion returns the build-injected ElevenBox version string.
func (a *App) GetAppVersion() string {
	return updater.CurrentVersion
}

// GetUpdateProgress returns the current update check/download/install progress snapshot.
func (a *App) GetUpdateProgress() model.UpdateProgress {
	a.updateMu.RLock()
	defer a.updateMu.RUnlock()
	cp := a.updateState
	if a.updateState.Info != nil {
		infoCopy := *a.updateState.Info
		cp.Info = &infoCopy
	}
	return cp
}

// CheckForUpdate checks GitHub Releases for a newer version of ElevenBox.
func (a *App) CheckForUpdate() (model.UpdateInfo, error) {
	return a.checkForUpdate(false)
}

func (a *App) checkForUpdate(silent bool) (model.UpdateInfo, error) {
	a.updateMu.Lock()
	if a.updating {
		cur := a.updateState
		a.updateMu.Unlock()
		if cur.Info != nil {
			return *cur.Info, nil
		}
		return model.UpdateInfo{CurrentVersion: updater.CurrentVersion}, errors.New("正在下载或安装更新，请稍候")
	}
	if !silent {
		a.updateState = model.UpdateProgress{
			Status:  "checking",
			Message: "正在检查 GitHub 最新版本...",
			Info:    a.updateState.Info,
		}
	}
	a.updateMu.Unlock()

	proxyPort := a.activeLocalProxyPort()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	info, err := updater.CheckForUpdate(ctx, proxyPort)
	if err != nil {
		if !silent {
			a.updateMu.Lock()
			a.updateState = model.UpdateProgress{
				Status:  "error",
				Message: "检查更新失败",
				Error:   err.Error(),
				Info:    &info,
			}
			a.updateMu.Unlock()
			a.runner.AddLog("warn", "updater", fmt.Sprintf("检查更新失败: %v", err))
		}
		return info, err
	}

	a.updateMu.Lock()
	if info.HasUpdate {
		a.updateState = model.UpdateProgress{
			Status:  "available",
			Message: fmt.Sprintf("发现新版本 %s", info.LatestVersion),
			Info:    &info,
		}
	} else {
		a.updateState = model.UpdateProgress{
			Status:  "up_to_date",
			Message: fmt.Sprintf("当前已是最新版本 (%s)", info.CurrentVersion),
			Info:    &info,
		}
	}
	a.updateMu.Unlock()

	return info, nil
}

// DownloadAndInstallUpdate downloads the latest GitHub release binary, verifies it,
// atomically swaps the executable, and restarts ElevenBox seamlessly.
func (a *App) DownloadAndInstallUpdate() error {
	a.updateMu.Lock()
	if a.updating {
		a.updateMu.Unlock()
		return errors.New("更新正在进行中，请稍候")
	}
	var info *model.UpdateInfo
	if a.updateState.Info != nil {
		cp := *a.updateState.Info
		info = &cp
	}
	a.updateMu.Unlock()

	if info == nil || !info.HasUpdate {
		checked, err := a.CheckForUpdate()
		if err != nil {
			return err
		}
		if !checked.HasUpdate {
			return errors.New("当前已是最新版本，无需更新")
		}
		info = &checked
	}

	if info.DownloadURL == "" {
		return errors.New("该 Release 暂无可自动下载的安装包，请点击前往 GitHub 页面手动下载")
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法定位当前程序路径: %w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	if err := updater.CheckWritableDir(exePath); err != nil {
		a.setUpdateError(err.Error(), info)
		return err
	}

	a.updateMu.Lock()
	if a.updating {
		a.updateMu.Unlock()
		return errors.New("更新正在进行中，请稍候")
	}
	a.updating = true
	a.updateState = model.UpdateProgress{
		Status:     "downloading",
		TotalBytes: info.AssetSize,
		Message:    fmt.Sprintf("正在准备下载 %s...", info.AssetName),
		Info:       info,
	}
	a.updateMu.Unlock()

	proxyPort := a.activeLocalProxyPort()
	a.runner.AddLog("info", "updater", fmt.Sprintf("开始下载更新 %s (%s)", info.LatestVersion, info.AssetName))

	go func(targetInfo model.UpdateInfo) {
		defer func() {
			a.updateMu.Lock()
			a.updating = false
			a.updateMu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		stagedPath, err := updater.DownloadAndStage(ctx, exePath, targetInfo, proxyPort, func(status string, downloaded, total int64, msg string) {
			pct := 0.0
			if total > 0 {
				pct = float64(downloaded) * 100 / float64(total)
				if pct > 100 {
					pct = 100
				}
			}
			a.updateMu.Lock()
			a.updateState = model.UpdateProgress{
				Status:          status,
				DownloadedBytes: downloaded,
				TotalBytes:      total,
				Percent:         pct,
				Message:         msg,
				Info:            &targetInfo,
			}
			a.updateMu.Unlock()
		})
		if err != nil {
			a.setUpdateError(err.Error(), &targetInfo)
			a.runner.AddLog("error", "updater", fmt.Sprintf("下载/校验更新失败: %v", err))
			return
		}

		a.updateMu.Lock()
		a.updateState = model.UpdateProgress{
			Status:          "installing",
			DownloadedBytes: targetInfo.AssetSize,
			TotalBytes:      targetInfo.AssetSize,
			Percent:         100,
			Message:         "校验通过，正在替换程序并准备重启...",
			Info:            &targetInfo,
		}
		a.updateMu.Unlock()

		// Cleanly stop proxy & flush state BEFORE swapping and restarting so OS network stays clean
		a.store.Flush()
		_ = a.Disconnect()
		if a.trayMgr != nil {
			a.trayMgr.Stop()
		}

		if err := updater.ApplyStagedBinary(exePath, stagedPath); err != nil {
			if a.trayMgr != nil {
				a.trayMgr.Start()
			}
			a.setUpdateError(err.Error(), &targetInfo)
			a.runner.AddLog("error", "updater", fmt.Sprintf("替换程序失败: %v", err))
			return
		}

		a.updateMu.Lock()
		a.updateState = model.UpdateProgress{
			Status:          "restarting",
			DownloadedBytes: targetInfo.AssetSize,
			TotalBytes:      targetInfo.AssetSize,
			Percent:         100,
			Message:         fmt.Sprintf("已更新至 %s，正在重启 ElevenBox...", targetInfo.LatestVersion),
			Info:            &targetInfo,
		}
		a.updateMu.Unlock()

		if err := updater.LaunchUpdatedExecutable(exePath, os.Getpid()); err != nil {
			a.setUpdateError(fmt.Sprintf("新版本已替换成功，但自动重启失败，请手动重新打开 ElevenBox: %v", err), &targetInfo)
			a.runner.AddLog("warn", "updater", fmt.Sprintf("自动重启失败: %v", err))
			return
		}

		a.mu.Lock()
		a.quitting = true
		a.mu.Unlock()

		time.Sleep(250 * time.Millisecond)
		os.Exit(0)
	}(*info)

	return nil
}

// OpenReleasePage opens the GitHub Release URL in the user's default browser.
func (a *App) OpenReleasePage(targetURL string) error {
	trimmed := strings.TrimSpace(targetURL)
	if !strings.HasPrefix(trimmed, "https://github.com/") {
		trimmed = updater.ReleasesPageURL()
	}
	if a.ctx != nil {
		wailsRuntime.BrowserOpenURL(a.ctx, trimmed)
		return nil
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", trimmed).Start()
	case "darwin":
		return exec.Command("open", trimmed).Start()
	default:
		return exec.Command("xdg-open", trimmed).Start()
	}
}

func (a *App) activeLocalProxyPort() int {
	if !a.runner.IsRunning() {
		return 0
	}
	if a.store.GetState().Routing.Mode == model.RoutingModeDirect {
		return 0
	}
	a.mu.RLock()
	port := a.activeMixedPort
	a.mu.RUnlock()
	if port > 0 {
		return port
	}
	return a.store.GetState().Settings.MixedPort
}

func (a *App) setUpdateError(msg string, info *model.UpdateInfo) {
	a.updateMu.Lock()
	a.updateState = model.UpdateProgress{
		Status:  "error",
		Message: "更新失败",
		Error:   msg,
		Info:    info,
	}
	a.updateMu.Unlock()
}

func (a *App) setError(msg string) {
	a.mu.Lock()
	a.lastError = msg
	a.mu.Unlock()
}

func (a *App) applyWindowTheme(theme string) {
	if a.trayMgr != nil {
		a.trayMgr.SetTheme(theme)
	}
	if a.ctx == nil {
		return
	}
	if theme == "dark" {
		wailsRuntime.WindowSetDarkTheme(a.ctx)
		wailsRuntime.WindowSetBackgroundColour(a.ctx, 11, 15, 25, 255)
	} else {
		wailsRuntime.WindowSetLightTheme(a.ctx)
		wailsRuntime.WindowSetBackgroundColour(a.ctx, 248, 250, 252, 255)
	}
}

func isLocalPortFree(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

const (
	portProbeRetries  = 3
	portProbeInterval = 150 * time.Millisecond
)

// isLocalPortFreeWithRetry retries briefly so a just-stopped core can release
// its listener before we decide the port needs to be avoided.
func isLocalPortFreeWithRetry(port int) bool {
	return portFreeAfterRetries(port, isLocalPortFree, portProbeRetries, portProbeInterval)
}

func portFreeAfterRetries(port int, check func(int) bool, retries int, interval time.Duration) bool {
	if check(port) {
		return true
	}
	for i := 0; i < retries; i++ {
		if interval > 0 {
			time.Sleep(interval)
		}
		if check(port) {
			return true
		}
	}
	return false
}

func portSkipped(port int, skip []int) bool {
	for _, s := range skip {
		if s == port {
			return true
		}
	}
	return false
}

func findNearbyFreePort(startPort int, skip ...int) int {
	return findNearbyFreePortWith(startPort, skip, isLocalPortFree, func() (int, error) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, err
		}
		defer ln.Close()
		if addr, ok := ln.Addr().(*net.TCPAddr); ok {
			return addr.Port, nil
		}
		return 0, errors.New("unexpected listener address")
	})
}

func findNearbyFreePortWith(startPort int, skip []int, isFree func(int) bool, fallback func() (int, error)) int {
	for p := startPort; p < startPort+50 && p <= 65535; p++ {
		if !portSkipped(p, skip) && isFree(p) {
			return p
		}
	}
	if fallback == nil {
		return 0
	}
	for i := 0; i < 8; i++ {
		p, err := fallback()
		if err != nil {
			return 0
		}
		if p > 0 && p <= 65535 && !portSkipped(p, skip) {
			return p
		}
	}
	return 0
}

func (a *App) invalidateHelperProbe() {
	a.helperProbeMu.Lock()
	a.helperProbeAt = time.Time{}
	a.helperProbeMu.Unlock()
}

func (a *App) probeHelperStatus(force bool) (installed bool, running bool) {
	a.helperProbeMu.Lock()
	if !force && !a.helperProbeAt.IsZero() && time.Since(a.helperProbeAt) < 2500*time.Millisecond {
		inst, run := a.helperInstalledCache, a.helperRunningCache
		a.helperProbeMu.Unlock()
		return inst, run
	}
	a.helperProbeMu.Unlock()

	inst := false
	run := false
	if a.helperClient != nil {
		inst = a.helperClient.IsInstalled()
		run = a.helperClient.IsAvailable()
		if run {
			inst = true
		}
	}

	a.helperProbeMu.Lock()
	a.helperInstalledCache = inst
	a.helperRunningCache = run
	a.helperProbeAt = time.Now()
	a.helperProbeMu.Unlock()
	return inst, run
}

func (a *App) canUseTun() bool {
	if network.IsAdmin() {
		return true
	}
	_, running := a.probeHelperStatus(true)
	return running
}

func generateSessionSecret() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成本地接口密钥失败: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func collectOutboundTags(active model.Node, all []model.Node) []string {
	seen := make(map[string]struct{}, len(all)+1)
	var tags []string
	if active.ID != "" {
		t := config.NodeOutboundTag(active.ID)
		seen[t] = struct{}{}
		tags = append(tags, t)
	}
	for _, n := range all {
		if n.ID == "" || n.Server == "" || n.Port <= 0 {
			continue
		}
		t := config.NodeOutboundTag(n.ID)
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		tags = append(tags, t)
	}
	return tags
}

func collectSceneTags(state model.AppState) []string {
	var tags []string
	seen := map[string]struct{}{}
	for _, route := range state.Routing.ServiceRoutes {
		if !route.Enabled || route.NodeID == "" {
			continue
		}
		if _, ok := config.LookupServicePreset(route.ServiceID); !ok {
			continue
		}
		if _, found := findNodeByID(state.Nodes, route.NodeID); !found {
			continue
		}
		tag := config.ServiceSceneTag(route.ServiceID)
		if _, exists := seen[tag]; exists {
			continue
		}
		seen[tag] = struct{}{}
		tags = append(tags, tag)
	}
	return tags
}

func findNodeByID(nodes []model.Node, id string) (model.Node, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
	}
	return model.Node{}, false
}

// The desktop meter owns the only core read, even with a hidden WebView.
func (a *App) runMeter(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.mu.RLock()
			quit := a.quitting
			a.mu.RUnlock()
			if quit {
				return
			}
			a.sampleTraffic()
		}
	}
}
func (a *App) sampleTraffic() {
	sample, up, down := a.runner.Sample()
	if up+down <= 0 {
		return
	}
	a.mu.RLock()
	active := a.activeNode
	a.mu.RUnlock()
	st := a.store.GetState()
	if active == "" {
		active = st.SelectedNodeID
	}
	group, name := "ungrouped", "未分组节点"
	if n, ok := findNodeByID(st.Nodes, active); ok {
		if n.SubscriptionID != "" {
			group = n.SubscriptionID
		}
		if n.GroupName != "" {
			name = n.GroupName
		}
		for _, sub := range st.Subscriptions {
			if sub.ID == group && sub.Name != "" {
				name = sub.Name
				break
			}
		}
	}
	a.store.RecordTrafficDelta(time.Now().Format(time.DateOnly), group, name, up, down, sample.Deltas)
}
