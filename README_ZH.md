# Savior 中文使用指南

Savior（希维尔）是一个轻量级 Go 游戏服务器框架，支持 TCP、KCP 和 WebSocket。网络层把字节交给业务层，消息格式、编解码和路由由你决定。可以只用长连接，也可以独立使用 Service、时间轮和有限状态机。

[快速启动](#快速启动) · [连接与回调](#连接与回调) · [发送与广播](#发送与广播) · [空闲检测](#空闲检测) · [Service](#service) · [停服顺序](#停服顺序) · [时间轮](#时间轮) · [有限状态机](#有限状态机)

## 快速启动

当前仓库的 [go.mod](go.mod) 声明 Go 1.21。下面的完整示例各自包含 `package main`，请分别运行。已有 Go 模块可以直接添加依赖，新项目可以这样开始。

```sh
mkdir savior-demo
cd savior-demo
go mod init example.com/savior-demo
go get github.com/mylilcat/savior
```

将下面的 TCP 回显示例保存为 `main.go`，执行 `go run .`。用 TCP 客户端连接 `127.0.0.1:8000`，发一段文本即可收到回显。按 Ctrl+C 触发正常停服。

```go
package main

import (
	"fmt"
	"time"

	"github.com/mylilcat/savior"
	"github.com/mylilcat/savior/net"
)

func main() {
	s := savior.New()
	s.BindPort("8000")
	s.SetProto(savior.TCP)
	s.SetOnConnectHandler(func(c net.Connection) {
		fmt.Println("连接建立", c.GetRemoteAddr())
	})
	s.SetOnReadHandler(func(c net.Connection, data []byte) {
		c.Send(data)
	})
	s.SetOnDisconnectHandler(func(c net.Connection) {
		fmt.Println("连接断开", c.GetRemoteAddr())
	})
	s.SetIdleMonitor(60, 0, time.Second)
	s.SetOnIdleHandler(func(c net.Connection) {
		c.Close()
	})
	s.Start()
}
```

| 配置 | 行为 |
| --- | --- |
| `s.BindPort("8000")` | 传端口字符串，框架监听 `0.0.0.0:8000` |
| `s.SetProto(savior.TCP)` | TCP。未设置或传入未知协议时也会使用 TCP |
| `s.SetProto(savior.KCP)` | KCP，使用 UDP 端口 |
| `s.SetProto(savior.WS)` | WebSocket，默认发送文本消息。发送二进制时先调用 `s.SetWebSocketMessageType(websocket.BinaryMessage)`，其中 `websocket` 来自 `github.com/gorilla/websocket` |
| `savior.EnableDebugLog()` | 在启动前调用，开启框架调试日志，默认关闭 |

**启动入口**用 `s := savior.New()` 创建实例。通常调用 `s.Start(services...)`，它注册并启动 Service，再开始监听，随后阻塞等待退出信号。只想启动网络监听可以调用 `s.ServerStart()`，它启动后返回，Service 和进程生命周期由调用方管理。不要对同一端口同时使用两个入口。

TCP、KCP、WS 监听失败都会直接 `panic(err)`，不受调试日志开关影响。此时已初始化的 Service 不会自动执行销毁回调。

## 连接与回调

三个协议共用 [net.Connection](net/connection.go) 接口。框架为每条连接启动一个发送协程和一个接收协程。

| 回调 | 执行方式与注意事项 |
| --- | --- |
| `SetOnConnectHandler` | 连接已登记，收发协程已启动。初始化可能与首个 `OnRead` 或断开回调重叠 |
| `SetOnReadHandler` | 在该连接的接收协程中同步执行。回调返回后才继续读取，长时间阻塞会延迟感知对端断开 |
| `SetOnDisconnectHandler` | 同一 Server 用一个协程串行处理关闭通知。耗时回调会拖慢其他连接的清理，通知队列满时 `Close()` 也可能等待 |
| `SetOnIdleHandler` | 空闲检查命中时执行。是否断开由业务层决定 |

网络回调应及时返回，并自行处理可能出现的异常。未捕获的 panic 可能导致进程退出。若多个回调或 Worker 共享玩家状态，需自行同步访问。

### 处理字节流

**一次 `OnRead` 不保证对应一条业务消息。** 框架每次最多向回调交付 4096 字节。TCP 可能合并或拆分消息。WebSocket 会先读取整条消息，再分块交付，例如 10000 字节会分成 4096、4096、1808 三次回调。4096 也不限制底层 WebSocket 整条消息的大小。

建议在业务协议中定义长度前缀或分隔符。为每条连接独立保存未解析的数据，每次收到字节后循环取出完整消息，保留末尾不完整的部分。校验长度后再分配内存，断开时清理解析状态。框架接管接收后，不要再自行调用 `c.Read()` 与它竞争读取。

### 绑定玩家与断开连接

认证成功后用 `c.SetId(uid)` 绑定业务 ID，框架不维护在线玩家表。ID 的类型是 `any`，未登录的连接也可能断开。下面的片段假设业务 ID 是字符串。

```go
func onDisconnect(c net.Connection) {
    uid, ok := c.GetId().(string)
    if !ok || uid == "" {
        return
    }
    // Check that c is still the active session before removing it. A player may have reconnected.
    // 从在线表移除前，先确认当前会话仍然对应 c，避免误删重连后的新会话。
    fmt.Println("会话断开", uid)
}
```

`IsConnected()` 表示框架记录的本地连接状态，无法即时探知断网。`Close()` 支持重复调用，关闭时不保证队列中尚未写出的消息送达。发送协程退出后会清理积压数据，业务层仍应及时解除旧连接引用。

## 发送与广播

| 方法 | 调用方何时返回 | 适用场景 |
| --- | --- | --- |
| `c.Send(data)` | 非阻塞地尝试入队，不等网络写入，也不等队列腾出空间。没有返回值 | 房间广播、状态同步 |
| `n, err := c.Write(data)` | 直接写底层连接，可能阻塞，返回写入字节数和错误 | 调用方自行管理写入时序并需要检查写入结果 |

**房间广播优先用 `Send`。** 每条连接有独立的发送协程和容量为 100 条消息的队列，按入队顺序串行写入。某个玩家的网络写入阻塞时，广播循环仍可继续向其他玩家提交消息。

```go
func broadcast(players []net.Connection, data []byte) {
    for _, c := range players {
        c.Send(data)
    }
}
```

- 连接已关闭或队列已满时，本次消息可能被丢弃。队列满时会尝试输出调试日志。`Send` 返回不代表入队成功，底层写入成功也不代表客户端已处理。关键消息需要业务确认机制。
- **`Send` 不复制字节内容。** 可以将同一份只读数据广播给多个玩家。发送后不要修改底层数组，也不要立即将它归还对象池。如果编码缓冲区必须复用，先用 `payload := bytes.Clone(buf)` 复制一次，再把 `payload` 广播出去，`bytes` 是 Go 标准库包。
- 不需要为每次 `Send` 再启动协程。避免在同一连接混用 `Send` 和直接 `Write`，否则可能打乱写入顺序。WebSocket 尤其需要保证同一时刻只有一个写入者。
- 旧版的 `util.KcpSend` 和 `util.KcpSendPoolInit` 已移除。KCP 广播直接使用 `c.Send(data)`。

## 空闲检测

在启动前配置 `s.SetIdleMonitor(readIdle, writeIdle, unit)`。下面只检测读空闲，命中后主动断开。

```go
s.SetIdleMonitor(60, 0, time.Second)
s.SetOnIdleHandler(func(c net.Connection) {
    c.Close()
})
```

- 某一项设为 0 就关闭该项，两项都是 0 时不启动检查。负数或无效单位会使本次设置被忽略。
- 两项同时启用时，任意一项超时都能触发回调。以较短的有效阈值作为检查周期。例如 `(60, 10, time.Second)` 也会命中持续上报数据、但服务端一直没有发送数据的连接。
- 检测按周期扫描，可能晚于阈值。未关闭的空闲连接可重复触发回调。框架不会自动踢人。
- `GetLastReadTime()` 在读取并完成回调后更新，`GetLastWriteTime()` 在发送协程成功写入后更新。直接调用 `Write` 不更新发送协程的记录。

## Service

Service 是可选的业务模块。用 `service.NewService(name)` 创建服务，调用 `RegisterActorFunction` 注册可通过名称调用的函数。服务名在进程内必须唯一且非空，配置和注册应在启动前完成。

### 选择调用方式

| 方法 | 等待行为 | 例子 |
| --- | --- | --- |
| `service.Call` | 同步等待函数执行完毕，无业务返回值 | `service.Call("online", "broadcast", "活动开始")` |
| `service.Call1` 至 `service.Call5` | 同步等待，按位置取出 1 到 5 个返回值 | `ok := service.Call1[bool]("online", "exists", uid)` |
| `service.AsyncCall` | 尝试提交后返回，不等待执行，不返回提交结果 | `service.AsyncCall("online", "broadcast", "活动开始")` |

**同一个 Service 内部禁止通过 `Call` 或 `Call1`～`Call5` 同步调用自己。** 需要结果时直接调用 Go 方法。若当前 Worker 在等待分配给自己的任务，或者三个 Worker 都在等待队列中的子任务，就没有 Worker 能继续完成这些调用。

例如下列 `login` 注册在 `game`。即使最外层使用 `AsyncCall("game", "login", uid)`，进入 `login` 后仍然占用一个 Worker。

```go
func (g *Game) login(uid string) {
    // Avoid this call. Waiting for a task on the same service can deadlock.
    // 避免这样调用。同步等待同一服务中的任务可能导致死锁。
    // p := service.Call1[*Player]("game", "loadPlayer", uid)

    p := g.loadPlayer(uid)
    if p == nil {
        return
    }
    // Continue the login process.
    // 继续处理登录。
}
```

跨 Service 可以同步调用，但要避免 `game → online → game` 之类的循环等待。同服务内可以用 `AsyncCall` 提交独立任务，前提是当前任务不会再等待它完成。

### 调度与失败行为

每个 Service 有 **3 个 Worker，每个 Worker 的任务队列容量为 100**。同步和异步任务共用这三个队列，按原子轮询分配。单个 Worker 串行执行，不同 Worker 可以并发执行。

- 先提交的异步任务可能后完成。即使是同一玩家，也可能分配到不同的 Worker。需要严格先后顺序的操作可放进同一个任务，多个任务共享的数据要自行同步。
- 选中的队列已满时会丢弃本次任务，不会自动改投其他 Worker。`AsyncCall` 没有成功回执，不适合单独承担必须送达的操作。
- 目标 Service 未注册时直接返回，有返回值的方法返回零值。**Service 已注册但函数不存在、执行发生 panic 或队列已满时，同步调用可能永久等待。** 当前没有内置超时，开启 Debug 可查看相关日志。
- 函数名、参数顺序、类型和返回值个数都要与注册函数匹配。`Call1`～`Call5` 使用类型断言，返回值不足、类型不匹配或把无动态类型的 `nil` 断言为 `error` 等接口时，调用方可能 panic。

### 完整示例

这个例子只启动 Service，演示同步修改、同步查询和跨服务异步通知。活动服务调用在线服务，在线服务遍历已登记的玩家，用 `fmt.Println` 模拟网络发送。

```go
package main

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/mylilcat/savior/service"
)

func main() {
	var players sync.Map
	var sent atomic.Int64

	campaign := service.NewService("campaign")
	online := service.NewService("online")

	campaign.SetInitFunc(func() { fmt.Println("加载活动") })
	online.SetInitFunc(func() { fmt.Println("加载在线数据") })
	campaign.SetDestroyFunc(func() { fmt.Println("活动已停止") })
	online.SetDestroyFunc(func() { fmt.Println("已通知人数", sent.Load()) })

	online.RegisterActorFunction("join", func(uid string) {
		players.Store(uid, true)
	})
	online.RegisterActorFunction("exists", func(uid string) bool {
		_, ok := players.Load(uid)
		return ok
	})
	online.RegisterActorFunction("broadcast", func(text string) {
		players.Range(func(uid, _ any) bool {
			fmt.Println(uid, text)
			sent.Add(1)
			return true
		})
	})
	campaign.RegisterActorFunction("announce", func(text string) {
		service.AsyncCall("online", "broadcast", text)
	})

	service.Register(campaign)
	service.Register(online)
	service.ServicesRun()

	service.Call("online", "join", "10001")
	if service.Call1[bool]("online", "exists", "10001") {
		service.Call("campaign", "announce", "活动开始")
	}
	service.ServicesStop()
}
```

搭配网络使用时，把上面从 `service.Register(campaign)` 开始的部分替换成网络配置和 `s.Start(campaign, online)`，由网络回调触发业务调用。**不要先手动注册，再把同一个 Service 传给 `Start`**，重复注册会 panic。

## 停服顺序

以 `s.Start(campaign, online)` 为例，Service 的生命周期如下。独立调用 `ServicesRun()` 和 `ServicesStop()` 时遵循相同的 Service 顺序。

| 阶段 | 执行顺序 |
| --- | --- |
| 注册、启动 Worker 池 | campaign → online |
| 所有 Worker 池启动后执行 `SetInitFunc` 注册的回调 | campaign → online |
| 收到 Ctrl+C 或 SIGTERM 后，依次停止各 Service 的 Worker 池 | campaign → online |
| 全部 Worker 退出后执行 `SetDestroyFunc` 注册的回调 | online → campaign |

停止每个池时，Worker 会完成当前任务并处理队列中的剩余任务，队列为空后退出。**逆序执行的只有销毁回调。** 如果 campaign 的收尾任务需要调用 online，应确保 online 的 Worker 此时仍在运行。向已经停止的 Service 投递同步任务可能卡住停服。

- 停服前协调网络请求、业务定时器和后台任务，避免继续提交新任务。框架不会在 `ServicesStop()` 之前自动封住所有入口。
- 在销毁回调中直接调用保存函数，等待写入完成并处理错误。此时 Worker 已退出，不能再依赖 `service.Call` 或 `AsyncCall` 保存数据。
- 共享资源应在最后一个使用者完成保存后再释放。强制终止进程无法保证执行销毁回调。
- 按进程生命周期注册并运行一批 Service。停服后不要对同一批 Service 再次执行 `ServicesRun()`。

## 时间轮

使用 [timer](timer/timer.go) 执行一次性延时任务和周期任务。下面用 50 毫秒步长、2000 个槽位创建时间轮。示例等待三次周期提醒，取消提醒后继续等到活动开始。

```go
package main

import (
	"fmt"
	"time"

	"github.com/mylilcat/savior/timer"
)

func main() {
	wheel := timer.NewTimer(50, time.Millisecond, 2000)
	wheel.Start()
	defer wheel.Stop()

	ready := make(chan struct{})
	wheel.AddTask(func() {
		fmt.Println("活动开始")
		close(ready)
	}, 1000)

	ticks := make(chan struct{}, 3)
	wheel.AddTaskWithID("notice", func() {
		ticks <- struct{}{}
	}, 200, timer.IntervalTask)

	for i := 0; i < 3; i++ {
		<-ticks
		fmt.Println("倒计时提醒", i+1)
	}
	wheel.Cancel("notice")
	<-ready
}
```

| 参数 | 含义 |
| --- | --- |
| `period` | 每次推进的步长。非正值按 1 处理，使用 `time.Millisecond` 时最小为 15 |
| `unit` | 步长与任务延时共用的单位。支持 `time.Microsecond`、`time.Millisecond`、`time.Second`、`time.Minute`、`time.Hour` |
| `slotNum` | 槽位数量，非正值默认 60。影响一圈覆盖的时间和任务分布，增加槽位不会缩短步长 |
| `delayTime` | 以 `unit` 计数，最小按 1 处理。上例的 `1000` 代表 1000 毫秒，无需再乘以 `time.Millisecond` |

- `AddTask` 默认使用 `timer.DelayTask`，只执行一次。`timer.IntervalTask` 首次等待指定延时，之后每次都从回调结束时重新计时。不同任务可以并发执行，调度时间可能有偏差。
- `AddTaskWithID` 可将多个任务分组，推荐使用字符串或整数 ID。`Cancel(id)` 取消整组任务，已经派发的回调仍可能完成。使用 `nil` 表示不分组。
- 可以在首次 `Start()` 前添加任务，延时从启动时计算。运行中调用 `Stop()` 会清理待执行任务，不等待已经开始的回调。再次启动会开始新一轮，停止期间添加的任务不接收。

## 有限状态机

[fsm](fsm/fsm.go) 适合处理 NPC 寻敌、攻击、技能阶段等状态切换。下面的示例从寻敌进入攻击，完成一次攻击后主动停止。

```go
package main

import (
	"fmt"
	"time"

	"github.com/mylilcat/savior/fsm"
)

func main() {
	search := fsm.NewState("寻敌")
	attack := fsm.NewState("攻击")
	machine := fsm.NewFiniteStateMachine(search)
	machine.SetPeriodAndUnit(50, time.Millisecond)

	done := make(chan struct{})
	scans := 0
	search.SetOnEnter(func() { fmt.Println("开始寻敌") })
	search.SetOnExecute(func() { scans++ })
	search.SetOnExit(func() { fmt.Println("发现目标") })

	found := fsm.NewTransition(attack)
	found.SetConvertCondition(func() bool { return scans >= 2 })
	search.AddTransitions(found)

	attack.SetOnEnter(func() { fmt.Println("准备攻击") })
	attack.SetOnExecute(func() {
		fmt.Println("攻击完成")
		machine.Stop()
		close(done)
	})

	machine.Start()
	<-done
}
```

- 在 `Start()` 前完成配置，不同状态机使用独立的 State。默认更新间隔和最小间隔均为 15 毫秒。`SetPeriodAndUnit` 的设置在下一次启动时生效。
- 按 `AddTransitions` 的添加顺序判断条件，每次更新最多转换一次。转换时依次执行旧状态的 `OnExit`、新状态的 `OnEnter`，接着执行当前状态的 `OnExecute`。推荐用 `SetOnExit`，旧名称 `SetOnExist` 仍可使用。
- 使用 `CurrentState()` 和 `IsRunning()` 查询状态。跨协程读取进入时间使用 `GetEnterTimestamp()`。更新单位为 `time.Second` 时返回 Unix 秒，其他单位返回 Unix 毫秒。
- 可在回调中调用 `Stop()`。停止不会等待在途回调，也不会自动触发 `OnExit`。再次启动时从当前状态进入。
