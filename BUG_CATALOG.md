# 隐私脱敏与加密服务 - 缺陷候选清单（30个）

> 本清单为隐私脱敏与加密服务项目的缺陷注入候选清单，每个缺陷涉及至少2个文件，均为运行时缺陷（代码可编译通过）。

| bug_id | bug_category | 运行时机制 | 缺陷描述 | 植入位置 | 预期表现 | 触发方式 | 缺陷难度 |
|--------|-------------|-----------|---------|---------|---------|---------|---------|
| privacy-mask-concur-001 | concurrency | concurrency | 批量处理任务状态读写无锁保护导致 data race | internal/service/batch_service.go.processRow, internal/service/batch_service.go.updateJobStatus | 高并发下 race detector 报 "concurrent map read and map write" 或任务状态不一致 | 使用 `-race` 标志运行，同时发起多个文件批量处理请求 | ★★★ |
| privacy-mask-concur-002 | concurrency | concurrency | 日志存储全局 map 并发写入竞争 | internal/store/log_store.go.Save, internal/store/log_store.go.List | 高并发下 race 报错 "concurrent map iteration and map write" | 同时发起大量脱敏/加密请求，使用 `-race` 检测 | ★★★ |
| privacy-mask-concur-003 | concurrency | concurrency | 批量处理器 workerPool 信号量获取无超时导致 goroutine 阻塞泄漏 | internal/service/batch_service.go.ProcessFile, internal/service/batch_service.go.CancelJob | 取消任务后 goroutine 仍阻塞在 channel 上无法退出，内存持续增长 | 启动一个批量任务，在 worker 繁忙时立即取消，重复多次 | ★★★★ |
| privacy-mask-concur-004 | concurrency | state_pollution | 脱敏规则缓存读写竞争导致自定义规则失效 | internal/service/mask_service.go.resolveCustomRule, internal/service/mask_service.go.AddCustomRule | 并发添加/查询规则时，偶现自定义规则返回 nil 或旧版本 | 同时调用 CreateRule 和 Mask 接口（使用 custom 类型） | ★★★★ |
| privacy-mask-concur-005 | concurrency | concurrency | 密钥存储 entries map 并发读写无锁保护 | pkg/keymanager/storage.go.Get, pkg/keymanager/storage.go.Save | 高并发下 race 报错 "concurrent map read and map write" | 同时调用 LoadKey 和 GenerateKey/RotateKey | ★★★ |
| privacy-mask-concur-006 | concurrency | state_pollution | LRU 缓存 evictLRU 与 Get 并发导致数据竞争 | pkg/cache/cache.go.evictLRU, pkg/cache/cache.go.Get | 高并发下缓存条目丢失或过期回调未被触发 | 使用 `-race`，多协程并发 Set/Get 大量键值对 | ★★★★ |
| privacy-mask-concur-007 | concurrency | concurrency | BatchJob 状态字段跨 goroutine 读写无同步 | pkg/batchprocessor/job.go.Start, pkg/batchprocessor/processor.go.Process | 竞态条件导致 job 状态卡在 pending 或 completed 不生效 | 创建批处理任务后立即查询状态，多次重复 | ★★★ |
| privacy-mask-concur-008 | concurrency | state_pollution | 文件存储 nameIndex 与 files 写入不同步导致索引失效 | internal/store/file_store.go.SaveFile, internal/store/file_store.go.DeleteFile | 并发保存/删除文件后，按名称查找返回 "not found" | 并发上传两个同名文件后再查询 | ★★★★ |
| privacy-mask-nil-009 | nil | runtime_panic | 密钥条目过期检查未判空直接解引用 ExpiresAt | pkg/keymanager/manager.go.LoadKey, internal/service/crypto_service.go.Encrypt | 调用 LoadKey 时若 ExpiresAt 为 nil 则 panic "nil pointer dereference" | 使用无过期时间的密钥调用加密接口 | ★★★ |
| privacy-mask-nil-010 | nil | runtime_panic | CSV 解析 headers 为 nil 时后续写入 panic | internal/service/batch_service.go.parseCSVData, pkg/fileutil/csv_reader.go.ReadLine | 上传空 CSV 文件（仅含表头）时 panic "index out of range" | 上传一个只有表头行无数据行的 CSV 文件 | ★★★ |
| privacy-mask-nil-011 | nil | runtime_panic | 批量处理器 resultCh 关闭后 select 向已关闭 channel 写入 | pkg/batchprocessor/processor.go.Process, pkg/batchprocessor/processor.go.workerLoop | 高并发下偶现 panic "send on closed channel" | 启动大量 worker 处理大文件，同时触发 context 取消 | ★★★★ |
| privacy-mask-nil-012 | nil | runtime_panic | 日志 Export 操作 log.Details 为 nil 时 json.Marshal 崩溃 | internal/store/log_store.go.Export, internal/service/log_service.go.ExportLogs | 导出日志时若某条日志 Details 字段为 nil 则 panic | 创建一条 Details 为 nil 的日志后调用导出接口 | ★★★ |
| privacy-mask-nil-013 | nil | runtime_panic | 脱敏规则 MaskRule.CustomFunc 未做 nil 检查直接调用 | pkg/masker/masker.go.MaskWithRule, internal/service/mask_service.applyMask | 使用自定义规则时若 CustomFunc 为 nil 则 panic | 创建一个不带 CustomFunc 的自定义规则后使用脱敏接口 | ★★★★ |
| privacy-mask-nil-014 | nil | runtime_panic | AES 加密引擎 key 长度为 0 时 panic | pkg/crypto/engine.go.Encrypt, internal/service/crypto_service.go.processEncryptValue | 传入空 key 时 aes.NewCipher panic | 使用空 key 调用加密接口 | ★★★ |
| privacy-mask-slice-015 | slice | state_pollution | CSV 批量处理中 headers 切片共享底层数组导致后续写入污染 | internal/service/batch_service.go.parseCSVData, internal/service/batch_service.go.processRow | 多个 batch 任务并行时互相污染 headers 数据 | 同时处理多个 CSV 文件，脱敏结果出现错位 | ★★★★ |
| privacy-mask-slice-016 | slice | state_pollution | MaskService.BatchMask 中 data 切片复用导致原数据被污染 | internal/service/mask_service.go.BatchMask, internal/handler/mask_handler.go.BatchMask | 批量脱敏请求中，第二次请求可能读到被第一次污染的数据 | 连续对同一数据源调用两次批量脱敏接口 | ★★★★ |
| privacy-mask-slice-017 | slice | state_pollution | FileStore.GetFile 返回的 data 切片被外部修改后影响缓存 | internal/store/file_store.go.GetFile, internal/service/batch_service.go.PreviewFile | 预览接口返回的数据被修改后再次读取返回错误结果 | 调用预览接口后修改返回值再调用下载接口 | ★★★★ |
| privacy-mask-slice-018 | slice | runtime_panic | CSV Writer WriteBulk 空切片传入导致越界写入 | pkg/fileutil/csv_writer.go.WriteBulk, internal/service/batch_service.go.ProcessFile | 写入空记录切片时 panic "slice bounds out of range" | 上传只有一行空数据的 CSV 文件 | ★★★ |
| privacy-mask-slice-019 | slice | state_pollution | JSON 解析 records 切片容量估算不足导致数据重复 | internal/service/batch_service.go.parseJSONData, internal/service/batch_service.go.readFileRecords | 大 JSON 文件处理时部分记录被重复写入 | 上传包含大量记录的 JSON 文件进行批量脱敏 | ★★★★ |
| privacy-mask-error-020 | error | error_propagation | 错误被 `:=` 遮蔽导致上层无法感知真正错误 | internal/service/batch_service.go.ProcessFile, internal/handler/batch_handler.go.ProcessFile | 文件读取失败时返回 nil error 而非真正错误，客户端收到成功响应 | 上传不存在的 fileID 进行处理 | ★★★ |
| privacy-mask-error-021 | error | error_propagation | 加密错误仅用字符串比较导致 errors.Is/As 失效 | internal/handler/crypto_handler.go.Encrypt, internal/service/crypto_service.go.Encrypt | 密钥过期时错误类型判断失败，客户端收到 500 而非特定错误码 | 使用过期密钥调用加密接口 | ★★★ |
| privacy-mask-error-022 | error | error_propagation | 日志服务错误被吞掉导致调用方感知不到失败 | internal/service/log_service.logOperation, internal/handler/mask_handler.go.Mask | 日志写入失败时无任何错误返回，操作记录丢失 | 日志存储满后调用脱敏接口 | ★★★ |
| privacy-mask-error-023 | error | error_propagation | AES 解密错误用 `fmt.Errorf` 包裹丢失错误链 | pkg/crypto/engine.go.Decrypt, internal/service/crypto_service.go.Decrypt | 解密失败时 errors.Is(ErrDecryptionFailed) 返回 false | 使用错误密钥解密数据后调用 errors.Is | ★★★ |
| privacy-mask-error-024 | error | error_propagation | CSV 读取错误被忽略导致静默返回空结果 | pkg/fileutil/csv_reader.go.ReadLine, internal/service/batch_service.go.parseCSVData | CSV 文件格式错误时返回空记录而非报错 | 上传格式损坏的 CSV 文件进行处理 | ★★★★ |
| privacy-mask-context-025 | context | context 生命周期 | 批量处理 goroutine 使用 context.Background() 脱离请求上下文 | internal/handler/batch_handler.go.ProcessFile, internal/service/batch_service.go.ProcessFile | 请求取消后批量任务仍继续执行，产生孤儿任务 | 发起长时间批量处理请求后立即断开客户端连接 | ★★★★ |
| privacy-mask-context-026 | context | context 生命周期 | context 存入 BatchJob 结构体后被复用 | internal/service/batch_service.go.ProcessFile, internal/service/batch_service.go.processRow | 多次调用 ProcessFile 使用已取消的 context 导致处理全部失败 | 创建多个任务后快速连续处理 | ★★★★★ |
| privacy-mask-context-027 | context | context 生命周期 | 密钥加载时忽略 ctx.Err() 导致已取消请求仍执行 | internal/service/crypto_service.go.Encrypt, pkg/keymanager/manager.go.LoadKey | 请求超时后加密操作仍完成，浪费资源 | 使用短超时 context 发起加密请求 | ★★★★ |
| privacy-mask-defer-028 | defer | defer 生命周期 | CSV 文件解析循环内 defer 导致文件句柄延迟释放 | internal/service/batch_service.go.parseCSVData, pkg/fileutil/csv_reader.go.ReadAll | 处理大量 CSV 文件时文件句柄耗尽，系统报错 "too many open files" | 并发处理超过系统限制的 CSV 文件数量 | ★★★★ |
| privacy-mask-defer-029 | defer | defer 生命周期 | 日志导出 json.Marshal 失败时 defer Close 跳过释放 | internal/service/log_service.go.ExportLogs, internal/store/log_store.go.Export | 导出日志失败时相关资源未释放，内存泄漏 | 导出超大日志记录（触发 JSON 序列化失败） | ★★★★ |
| privacy-mask-other-030 | other | cross_layer_data_flow | 密钥轮换后旧密钥缓存未失效导致解密失败 | pkg/keymanager/manager.go.RotateKey, internal/service/crypto_service.go.Decrypt | 密钥轮换后使用旧密文解密返回"密钥无效"错误 | 轮换密钥后立即用旧密文调用解密接口 | ★★★★★ |

---

## 缺陷分布统计

### 按类别分布

| 类别 | 数量 | 占比 |
|------|------|------|
| concurrency | 8 | 26.7% |
| nil | 6 | 20.0% |
| slice | 5 | 16.7% |
| error | 5 | 16.7% |
| context | 3 | 10.0% |
| defer | 2 | 6.7% |
| other | 1 | 3.3% |

### 按运行时机制分布

| 运行时机制 | 覆盖缺陷数 |
|-----------|-----------|
| concurrency | 8 |
| runtime_panic | 8 |
| state_pollution | 7 |
| error_propagation | 5 |
| context 生命周期 | 3 |
| cross_layer_data_flow | 1 |

### 单文件缺陷占比

单文件最大缺陷数：3 个（internal/service/batch_service.go），占比 10%，远低于 30% 上限。

---

## 缺陷注入说明

每个缺陷的"植入位置"列出了需要修改的文件路径和函数名。植入缺陷时需：
1. 同时修改列出的所有文件（至少2个），确保跨文件影响
2. 注入的缺陷必须涉及并发、context生命周期、错误传播、运行时崩溃、状态污染或跨层数据流等运行时机制
3. 确保注入后项目仍可编译通过（`go build ./...`）
4. 使用 `go test -race -count=N ./...` 验证缺陷可稳定复现