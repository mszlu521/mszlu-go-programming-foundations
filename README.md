# Go 语言基础课程源码

本仓库保存课程完成后的 Go 参考实现。学习步骤、练习与答案以课程正文为准；这里的代码用于课后对照。

## 内容

- `main.go`：任务 CLI，支持添加、列表、待办筛选、完成、恢复、JSON 快照导出和退出。
- `main_test.go`、`reopen_test.go`、`stage0_handoff_test.go`：任务模型、输入输出故障、恢复及快照格式测试。
- `basics/`：函数、参数、返回值和表驱动测试示例。
- `stage0-handoff.v1.json`：供快照测试读取的示例文件，不是你的运行数据。

## 检查

需要 Go 1.23.1 或更新工具链。在仓库根目录执行：

```text
go version
go test -count=1 ./...
go vet ./...
```

PowerShell、bash 和 zsh 都可运行上述命令。运行最终 CLI：

```text
go run .
```

中文命令会写入中文标题。交互示例：

```text
add 复习 HTTP 状态码
done 1
pending
handoff stage0-handoff-learner.v1.json
quit
```

`handoff` 只在收到命令时导出当前内存快照。它要求输出文件不存在，不会覆盖旧文件，也不会让任务在下次启动时自动恢复。命令正常退出后，未导出的任务随进程结束而消失。

任务标题最多 80 个 Unicode 码点，清单最多 100 条。项目使用 Go 标准库，不包含 HTTP 服务、数据库、认证或多进程共享状态。
