# Savior

Savior（希维尔）是一个轻量级 Go 游戏服务器框架。支持 TCP、KCP 和 WebSocket，提供可选的 Service、时间轮和有限状态机。消息格式、编解码和路由由业务层决定。

**[中文使用指南与可运行示例](README_ZH.md)** · [快速启动](README_ZH.md#快速启动) · [连接与回调](README_ZH.md#连接与回调) · [停服顺序](README_ZH.md#停服顺序) · [时间轮](README_ZH.md#时间轮) · [有限状态机](README_ZH.md#有限状态机)

## 快速安装

在已有 Go 模块中执行，当前仓库使用 Go 1.21 或更高版本。

```sh
go get github.com/mylilcat/savior
```

## 常用接口

| 场景 | 推荐用法 |
| --- | --- |
| 启动长连接服务 | 用 `s := savior.New()` 创建实例，设置端口、协议和回调，再调用 `s.Start()` |
| [房间广播](README_ZH.md#发送与广播) | `conn.Send(data)` 非阻塞入队，队列满时丢弃。发送后保持切片内容不变 |
| 直接写入 | `conn.Write(data)` 可能阻塞，需要检查返回值 |
| [同步调用](README_ZH.md#service) | `service.Call` 等待执行完成，`Call1`～`Call5` 接收返回值。**同一个 Service 内直接调用 Go 方法，禁止通过同步 Call 调用自己** |
| 异步通知 | `service.AsyncCall` 不等待执行，不保证执行顺序或送达 |
| [空闲连接处理](README_ZH.md#空闲检测) | `s.SetIdleMonitor` 配合 `s.SetOnIdleHandler`，由回调决定是否关闭连接 |
