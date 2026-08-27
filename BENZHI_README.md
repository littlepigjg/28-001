# 基于 Go 实现的敏感数据脱敏与加密服务，一款隐私保护工具，完成对手机号、身份证、邮箱、银行卡等敏感字段的脱敏和加密处理

## 项目简介

**privacy-mask** 是一个基于 Go 语言标准库构建的敏感数据脱敏与加密服务，旨在为各类敏感数据提供一站式隐私保护解决方案。

### 核心功能

- **数据脱敏（Masking）**：支持手机号、身份证号、邮箱、银行卡号、姓名、地址、IP地址、密码等多种敏感字段的脱敏处理，采用自定义规则替换中间字符为 `*` 等占位符
- **加密引擎（Encryption）**：实现 AES-128/AES-256-CBC 和 GCM 模式的对称加密，支持密钥管理、轮换、过期策略等完整生命周期
- **密钥管理（Key Management）**：密钥以 JSON 格式存储在本地文件中，支持密钥生成、轮换、删除、使用量追踪、自动过期等特性
- **批量处理（Batch Processing）**：支持上传 CSV/JSON 文件，指定需要脱敏或加密的列，异步处理后生成新文件供下载
- **字段识别（Field Detection）**：自动识别上传文件中的敏感字段类型（手机号、身份证、邮箱等），提供脱敏建议
- **操作日志（Audit Logging）**：完整记录每一次操作的操作人、时间、处理记录数、耗时、状态等信息，支持查询、统计和导出
- **预览接口（Preview）**：在正式处理前可预览前几条数据的处理结果
- **监控指标（Metrics）**：提供请求总量、错误率、响应耗时、各端点统计等运行时指标

### 技术特性

- 纯 Go 标准库实现，零第三方依赖
- 自研 HTTP 路由器，支持路由分组、中间件链式调用、参数提取
- 优雅关闭（监听 SIGINT/SIGTERM），资源安全回收
- 结构化日志，支持多种级别和输出方式
- 统一响应格式与错误码体系
- 内置限流、CORS、请求ID、异常恢复等中间件
- 提供前端页面，可视化操作

---

## 目录结构

```
privacy-mask/
├── cmd/
│   └── server/
│       └── main.go                    # 入口文件，初始化组件、启动服务、优雅关闭
├── internal/
│   ├── config/
│   │   ├── config.go                  # 配置结构定义与加载逻辑
│   │   ├── defaults.go                # 默认配置值
│   │   └── loader.go                  # 配置文件加载与环境变量覆盖
│   ├── handler/
│   │   ├── mask_handler.go            # 脱敏接口处理器
│   │   ├── crypto_handler.go          # 加密/解密/密钥接口处理器
│   │   ├── batch_handler.go           # 批量文件处理接口处理器
│   │   ├── log_handler.go             # 操作日志接口处理器
│   │   ├── field_handler.go           # 字段识别接口处理器
│   │   └── health_handler.go          # 健康检查接口处理器
│   ├── model/
│   │   ├── request.go                 # 请求数据模型
│   │   ├── response.go                # 响应数据模型
│   │   ├── log.go                     # 操作日志模型
│   │   ├── field.go                   # 字段识别与列映射模型
│   │   ├── api.go                     # API 通用模型与工具
│   │   ├── key.go                     # 密钥扩展模型与策略
│   │   └── metrics.go                 # 指标与告警模型
│   ├── service/
│   │   ├── mask_service.go            # 脱敏业务逻辑
│   │   ├── crypto_service.go          # 加密/解密业务逻辑
│   │   ├── batch_service.go           # 批量处理业务逻辑
│   │   ├── log_service.go             # 日志业务逻辑
│   │   └── field_service.go           # 字段识别业务逻辑
│   └── store/
│       ├── store.go                   # 存储层通用接口
│       ├── log_store.go               # 日志存储（内存实现）
│       ├── file_store.go              # 文件存储（内存实现）
│       └── mask_rule_store.go         # 脱敏规则存储（内存实现）
├── pkg/
│   ├── logger/
│   │   └── logger.go                  # 结构化日志
│   ├── response/
│   │   ├── response.go                # 统一响应格式
│   │   └── errors.go                  # 错误码与错误处理
│   ├── masker/
│   │   ├── masker.go                  # 脱敏引擎核心
│   │   └── rules.go                   # 脱敏规则定义
│   ├── crypto/
│   │   ├── engine.go                  # 加密引擎（AES-CBC/GCM）
│   │   └── hash.go                    # 哈希工具
│   ├── keymanager/
│   │   ├── manager.go                 # 密钥管理器
│   │   └── storage.go                 # 密钥持久化（JSON 文件）
│   ├── fieldident/
│   │   ├── identifier.go              # 字段识别器
│   │   └── patterns.go                # 敏感字段识别模式
│   ├── fileutil/
│   │   ├── csv_reader.go              # CSV 文件读取
│   │   ├── csv_writer.go              # CSV 文件写入
│   │   ├── json_reader.go             # JSON 文件读取
│   │   ├── json_writer.go             # JSON 文件写入
│   │   └── io.go                      # IO 通用工具
│   ├── batchprocessor/
│   │   ├── processor.go               # 批量处理器
│   │   └── job.go                     # 批量任务模型
│   ├── validator/
│   │   ├── validator.go               # 参数校验器
│   │   └── rules.go                   # 校验规则
│   ├── cache/
│   │   └── cache.go                   # 内存缓存
│   ├── metrics/
│   │   └── metrics.go                 # 运行时指标收集
│   ├── middleware/
│   │   └── middleware.go              # HTTP 中间件集合
│   ├── router/
│   │   └── router.go                  # 自研 HTTP 路由器
│   ├── encryptor/
│   │   └── encryptor.go               # 加密辅助工具
│   ├── compressor/
│   │   └── compressor.go              # 数据压缩工具
│   ├── sanitizer/
│   │   └── sanitizer.go               # 输入清洗工具
│   ├── detector/
│   │   └── detector.go                # 数据类型检测器
│   └── audit/
│       └── audit.go                   # 审计工具
├── static/
│   ├── index.html                     # 前端页面
│   ├── css/
│   │   └── style.css                   # 样式
│   └── js/
│       └── app.js                     # 前端脚本
├── go.mod                             # Go 模块定义
├── go.sum                             # 依赖校验
├── benzhi.Dockerfile                  # 评测 Dockerfile
├── build_benzhi_docker.sh             # Docker 构建脚本
├── BENZHI_README.md                   # 项目说明文档
├── BUG_CATALOG.md                     # 缺陷候选清单
└── .dockerignore                      # Docker 忽略文件
```

---

## API 文档

### 通用响应格式

所有接口采用统一的 JSON 响应格式：

**成功响应：**
```json
{
  "code": 0,
  "message": "success",
  "data": { ... },
  "requestId": "req-20260827..."
}
```

**错误响应：**
```json
{
  "code": 50001,
  "message": "internal server error",
  "data": "error detail"
}
```

**分页响应：**
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [ ... ],
    "total": 100,
    "page": 1,
    "pageSize": 10
  }
}
```

**错误码定义：**

| 错误码 | HTTP 状态码 | 说明 |
|--------|------------|------|
| 0 | 200 | 成功 |
| 40001 | 400 | 参数无效 |
| 40002 | 400 | 格式错误 |
| 40003 | 400 | 缺少必填字段 |
| 40101 | 401 | 未授权 |
| 40301 | 403 | 禁止访问 |
| 40401 | 404 | 资源不存在 |
| 42901 | 429 | 请求过于频繁 |
| 50001 | 500 | 内部服务器错误 |
| 50003 | 500 | 加密失败 |
| 50004 | 500 | 解密失败 |
| 50005 | 500 | 文件处理错误 |

---

### 健康检查接口

#### 1. 健康检查

检查服务整体健康状态，包含运行时信息。

- **Method**: `GET`
- **Path**: `/api/v1/health`

**请求参数**: 无

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "status": "ok",
    "uptime": "1h30m25s",
    "version": "1.0.0",
    "appName": "privacy-mask",
    "dbStatus": "connected",
    "storageOk": true,
    "encryptionOk": true,
    "timestamp": "2026-08-27T10:30:00Z",
    "details": {
      "go_version": "go1.22",
      "goroutines": 5,
      "memory_alloc": "2.5 MB",
      "cpu_count": 4
    }
  }
}
```

#### 2. 就绪检查

检查服务是否准备就绪，可以接收生产流量。

- **Method**: `GET`
- **Path**: `/api/v1/health/ready`

**请求参数**: 无

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "status": "ok",
    "version": "1.0.0",
    "timestamp": "2026-08-27T10:30:00Z",
    "checks": {
      "service": "ok",
      "memory": "ok",
      "dependencies": "ok"
    }
  }
}
```

---

### 脱敏接口

#### 3. 执行脱敏

对指定数据进行脱敏处理。

- **Method**: `POST`
- **Path**: `/api/v1/mask`

**请求体**:
```json
{
  "data": [
    {
      "columns": ["phone", "email"],
      "values": {
        "phone": "13812345678",
        "email": "test@example.com"
      }
    }
  ],
  "columnConfigs": [
    {
      "column": "phone",
      "maskType": "phone"
    },
    {
      "column": "email",
      "maskType": "email"
    }
  ]
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| data | array | 是 | 待脱敏的数据，每项包含 columns（列名）和 values（键值对） |
| columnConfigs | array | 是 | 列配置，指定每列的脱敏类型 |
| maskAll | boolean | 否 | 是否对所有字段脱敏 |

**columnConfigs 字段说明**:
| 字段 | 类型 | 说明 |
|------|------|------|
| column | string | 列名 |
| maskType | string | 脱敏类型：phone / idcard / email / bankcard / name / address / ip / password / generic / custom |
| pattern | string | 自定义脱敏模式（可选） |
| keepStart | int | 保留前 N 位（可选） |
| keepEnd | int | 保留后 N 位（可选） |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "results": [
      {
        "rowIndex": 0,
        "original": {
          "phone": "13812345678",
          "email": "test@example.com"
        },
        "masked": {
          "phone": "138****5678",
          "email": "t***@example.com"
        },
        "success": true
      }
    ],
    "successCount": 1,
    "failureCount": 0,
    "totalCount": 1,
    "durationMs": 5,
    "processedAt": "2026-08-27T10:30:00Z"
  }
}
```

#### 4. 批量脱敏

对表格数据（带表头）进行批量脱敏处理。

- **Method**: `POST`
- **Path**: `/api/v1/mask/batch`

**请求体**:
```json
{
  "headers": ["phone", "email", "id_card"],
  "data": [
    ["13812345678", "test@example.com", "110101199001011234"],
    ["13987654321", "user@test.com", "320102198505051234"]
  ],
  "columnConfigs": [
    {"column": "phone", "maskType": "phone"},
    {"column": "email", "maskType": "email"},
    {"column": "id_card", "maskType": "idcard"}
  ]
}
```

**响应格式**: 与 `/api/v1/mask` 响应相同。

#### 5. 查询脱敏规则列表

获取当前已配置的脱敏规则列表。

- **Method**: `GET`
- **Path**: `/api/v1/mask/rules`

**请求参数**（Query）:
| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| page | int | 1 | 页码 |
| pageSize | int | 10 | 每页数量 |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "list": [
      {
        "id": "rule-001",
        "name": "手机号脱敏",
        "maskType": "phone_custom",
        "maskChar": "*",
        "keepHead": 3,
        "keepTail": 4,
        "status": "active",
        "isDefault": true
      }
    ],
    "total": 9,
    "page": 1,
    "pageSize": 10
  }
}
```

#### 6. 创建脱敏规则

创建自定义脱敏规则。

- **Method**: `POST`
- **Path**: `/api/v1/mask/rules`

**请求体**:
```json
{
  "name": "自定义脱敏规则",
  "description": "对用户名脱敏",
  "maskType": "username_custom",
  "maskChar": "*",
  "keepHead": 2,
  "keepTail": 2,
  "tags": ["user", "custom"]
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| name | string | 是 | 规则名称 |
| maskType | string | 是 | 脱敏类型标识 |
| description | string | 否 | 规则描述 |
| maskChar | string | 否 | 脱敏字符，默认 `*` |
| keepHead | int | 否 | 保留前 N 位 |
| keepTail | int | 否 | 保留后 N 位 |
| maskCount | int | 否 | 固定脱敏位数 |
| tags | array | 否 | 标签列表 |

**响应**: 返回创建的规则对象。

#### 7. 更新脱敏规则

- **Method**: `PUT`
- **Path**: `/api/v1/mask/rules/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 规则 ID |

**请求体**: 与创建规则相同，所有字段均为可选。

**响应**: 返回更新后的规则对象。

#### 8. 删除脱敏规则

- **Method**: `DELETE`
- **Path**: `/api/v1/mask/rules/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 规则 ID |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "id": "rule-001",
    "message": "rule deleted successfully"
  }
}
```

---

### 加密接口

#### 9. 数据加密

使用指定密钥对数据进行 AES 加密。

- **Method**: `POST`
- **Path**: `/api/v1/crypto/encrypt`

**请求体**:
```json
{
  "plaintext": "需要加密的敏感数据",
  "keyId": "default",
  "algorithm": "aes-256-gcm",
  "context": "additional authenticated data"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| plaintext | string | 是 | 待加密明文 |
| keyId | string | 是 | 使用的密钥 ID |
| algorithm | string | 否 | 加密算法：aes-256-cbc / aes-256-gcm / aes-128-cbc / aes-128-gcm，默认 aes-256-gcm |
| context | string | 否 | GCM 模式的附加认证数据 |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "ciphertext": "base64编码的密文",
    "keyId": "default",
    "algorithm": "aes-256-gcm",
    "nonce": "base64编码的随机数",
    "tag": "base64编码的认证标签",
    "encryptedAt": "2026-08-27T10:30:00Z"
  }
}
```

#### 10. 数据解密

对加密数据进行解密。

- **Method**: `POST`
- **Path**: `/api/v1/crypto/decrypt`

**请求体**:
```json
{
  "ciphertext": "base64编码的密文",
  "keyId": "default",
  "algorithm": "aes-256-gcm",
  "context": "additional authenticated data"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| ciphertext | string | 是 | 待解密密文（base64 编码） |
| keyId | string | 是 | 使用的密钥 ID |
| algorithm | string | 否 | 加密算法 |
| context | string | 否 | GCM 模式的附加认证数据 |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "plaintext": "解密后的原文",
    "keyId": "default",
    "algorithm": "aes-256-gcm",
    "decryptedAt": "2026-08-27T10:30:00Z"
  }
}
```

#### 11. 生成密钥

生成新的加密密钥。

- **Method**: `POST`
- **Path**: `/api/v1/crypto/keys`

**请求体**:
```json
{
  "algorithm": "aes-256",
  "description": "默认密钥",
  "tag": "production"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| algorithm | string | 否 | 算法类型，默认 aes-256 |
| description | string | 否 | 密钥描述 |
| tag | string | 否 | 标签 |
| expireDays | int | 否 | 过期天数 |

**响应**: 返回密钥信息（KeyInfo）。

#### 12. 查询密钥列表

获取所有密钥信息。

- **Method**: `GET`
- **Path**: `/api/v1/crypto/keys`

**请求参数**（Query）:
| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| page | int | 1 | 页码 |
| pageSize | int | 10 | 每页数量 |
| filter | string | - | 过滤器（按状态/标签过滤） |

**响应**: 分页返回密钥信息列表。

#### 13. 查询单个密钥

- **Method**: `GET`
- **Path**: `/api/v1/crypto/keys/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 密钥 ID |

**响应**: 返回完整的密钥信息（含状态、使用统计、过期时间等）。

#### 14. 密钥轮换

创建新版本密钥，旧密钥标记为 deprecated。

- **Method**: `PUT`
- **Path**: `/api/v1/crypto/keys/{id}/rotate`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 待轮换的密钥 ID |

**请求体**:
```json
{
  "newDescription": "新版本描述",
  "deleteOld": false
}
```

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "oldKey": { "keyId": "xxx", "status": "deprecated" },
    "newKey": { "keyId": "yyy", "status": "active" }
  }
}
```

#### 15. 删除密钥

- **Method**: `DELETE`
- **Path**: `/api/v1/crypto/keys/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 密钥 ID |

**响应**: 返回删除结果。

---

### 批量处理接口

#### 16. 上传文件

上传 CSV 或 JSON 文件用于批量处理。

- **Method**: `POST`
- **Path**: `/api/v1/batch/upload`

**请求方式**: `multipart/form-data` 或原始 Body 上传

**请求参数**:
| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| file | file | 否 | 文件（multipart 方式） |
| fileName | string | 否 | 文件名（默认自动生成） |
| 文件路径参数 | - | - | 也支持通过 URL query `fileName` 指定 |

也支持直接发送 JSON body（base64 编码文件数据）:
```json
{
  "fileName": "data.csv",
  "fileSize": 1024,
  "contentType": "text/csv",
  "fileData": "base64编码的文件内容"
}
```

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "fileId": "file-1724749200000-1024",
    "fileName": "data.csv",
    "fileSize": 1024,
    "format": "csv",
    "rowCount": 100,
    "columns": ["phone", "email", "id_card"],
    "uploadedAt": "2026-08-27T10:30:00Z",
    "expiresAt": "2026-08-28T10:30:00Z"
  }
}
```

#### 17. 处理文件

对已上传的文件发起异步批量处理任务。

- **Method**: `POST`
- **Path**: `/api/v1/batch/process`

**请求体**:
```json
{
  "fileId": "file-1724749200000-1024",
  "operationType": "mask",
  "columnMappings": [
    {
      "sourceColumn": "phone",
      "operationType": "mask",
      "maskType": "phone",
      "enabled": true
    },
    {
      "sourceColumn": "email",
      "operationType": "mask",
      "maskType": "email",
      "enabled": true
    }
  ],
  "outputFormat": "csv",
  "skipError": false
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| fileId | string | 是 | 已上传文件的 ID |
| operationType | string | 是 | 操作类型：mask / encrypt |
| columnMappings | array | 否 | 列映射配置 |
| outputFormat | string | 否 | 输出格式：csv / json |
| skipError | boolean | 否 | 是否跳过错误行 |
| previewOnly | boolean | 否 | 仅预览不生成下载文件 |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "jobId": "job-1724749200000",
    "status": "pending",
    "progress": 0,
    "createdAt": "2026-08-27T10:30:00Z"
  }
}
```

#### 18. 查询任务列表

- **Method**: `GET`
- **Path**: `/api/v1/batch/jobs`

**请求参数**（Query）:
| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| page | int | 1 | 页码 |
| pageSize | int | 10 | 每页数量 |

**响应**: 分页返回批量任务列表。

#### 19. 查询任务状态

- **Method**: `GET`
- **Path**: `/api/v1/batch/jobs/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 任务 ID |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "jobId": "job-1724749200000",
    "status": "completed",
    "progress": 100,
    "currentRow": 100,
    "totalRows": 100,
    "resultFileURL": "/api/v1/batch/files/file-xxx/download",
    "statistics": {
      "totalRows": 100,
      "successRows": 98,
      "failedRows": 2
    },
    "createdAt": "2026-08-27T10:30:00Z",
    "completedAt": "2026-08-27T10:30:05Z"
  }
}
```

**任务状态值**: `pending` / `processing` / `completed` / `failed` / `cancelled`

#### 20. 取消任务

- **Method**: `POST`
- **Path**: `/api/v1/batch/jobs/{id}/cancel`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 任务 ID |

**响应**: 返回取消结果。

#### 21. 预览文件

预览已上传文件的内容（前 N 行）。

- **Method**: `GET`
- **Path**: `/api/v1/batch/files/{id}/preview`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 文件 ID |

**请求参数**（Query）:
| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| limit | int | 20 | 预览行数（最大 100） |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "fileId": "file-xxx",
    "rows": 20,
    "columns": ["phone", "email", "id_card"],
    "data": [
      ["13812345678", "test@example.com", "110101199001011234"],
      ["13987654321", "user@test.com", "320102198505051234"]
    ]
  }
}
```

#### 22. 下载处理结果

下载批量处理后的文件。

- **Method**: `GET`
- **Path**: `/api/v1/batch/files/{id}/download`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 文件 ID |

**响应**: 返回文件二进制流，Content-Disposition 头中包含文件名。

---

### 日志接口

#### 23. 查询操作日志

分页查询操作日志，支持多条件筛选。

- **Method**: `GET`
- **Path**: `/api/v1/logs`

**请求参数**（Query）:
| 参数 | 类型 | 说明 |
|------|------|------|
| page | int | 页码，默认 1 |
| pageSize | int | 每页数量，默认 10 |
| userId | string | 按用户 ID 筛选 |
| operationType | string | 按操作类型筛选（mask/encrypt/decrypt/batch 等） |
| status | string | 按状态筛选（success/failed/partial） |
| keyword | string | 关键词搜索 |
| startTime | string | 开始时间（RFC3339 格式） |
| endTime | string | 结束时间（RFC3339 格式） |

**响应**: 分页返回日志列表。

#### 24. 查询单条日志

- **Method**: `GET`
- **Path**: `/api/v1/logs/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 日志 ID |

**响应**: 返回完整的操作日志详情，包含操作人、操作类型、时间、记录数、耗时、客户端IP、User-Agent 等。

#### 25. 日志统计

按时间范围统计操作日志的汇总数据。

- **Method**: `GET`
- **Path**: `/api/v1/logs/statistics`

**请求参数**（Query）:
| 参数 | 类型 | 说明 |
|------|------|------|
| startTime | string | 开始时间（RFC3339 格式） |
| endTime | string | 结束时间（RFC3339 格式） |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "totalCount": 1520,
    "successCount": 1480,
    "failureCount": 40,
    "totalDuration": 360000,
    "avgDuration": 237,
    "totalRecords": 15200,
    "operationBreakdown": {
      "mask": 800,
      "encrypt": 500,
      "decrypt": 200,
      "batch": 20
    }
  }
}
```

#### 26. 删除日志

- **Method**: `DELETE`
- **Path**: `/api/v1/logs/{id}`

**路径参数**:
| 参数 | 说明 |
|------|------|
| id | 日志 ID |

**响应**: 返回删除结果。

#### 27. 导出日志

将日志导出为 JSON 或 CSV 格式文件下载。

- **Method**: `GET`
- **Path**: `/api/v1/logs/export`

**请求参数**（Query）:
| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| format | string | json | 导出格式：json / csv |
| userId | string | - | 按用户 ID 筛选 |
| operationType | string | - | 按操作类型筛选 |
| status | string | - | 按状态筛选 |
| startTime | string | - | 开始时间 |
| endTime | string | - | 结束时间 |

**响应**: 返回文件二进制流。

---

### 字段识别接口

#### 28. 字段检测

自动检测数据中的敏感字段类型。

- **Method**: `POST`
- **Path**: `/api/v1/fields/detect`

**请求体**:
```json
{
  "headers": ["phone", "email", "id_card", "name"],
  "sampleData": [
    ["13812345678", "test@example.com", "110101199001011234", "张三"],
    ["13987654321", "user@test.com", "320102198505051234", "李四"]
  ]
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| headers | array | 是 | 字段名列表 |
| sampleData | array | 否 | 示例数据（二维字符串数组） |
| data | object | 否 | 替代格式，包含 `samples` 字段 |

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "detections": [
      {
        "fieldName": "phone",
        "detectedType": "phone",
        "confidence": 0.98,
        "isSensitive": true,
        "suggestedMaskType": "phone",
        "suggestedEncrypt": false
      },
      {
        "fieldName": "email",
        "detectedType": "email",
        "confidence": 0.95,
        "isSensitive": true,
        "suggestedMaskType": "email",
        "suggestedEncrypt": false
      }
    ],
    "totalFields": 4,
    "sensitiveCount": 4,
    "detectedAt": "2026-08-27T10:30:00Z"
  }
}
```

**支持的字段类型检测**:
- phone（手机号）、email（邮箱）、idcard（身份证号）、bankcard（银行卡号）
- name（姓名）、address（地址）、ip（IP 地址）、password（密码）
- string、integer、float、boolean、date、datetime

#### 29. 验证列映射

验证批量处理的列映射配置是否合法。

- **Method**: `POST`
- **Path**: `/api/v1/fields/validate`

**请求体**:
```json
{
  "mappings": [
    {
      "sourceColumn": "phone",
      "operationType": "mask",
      "maskType": "phone",
      "enabled": true
    },
    {
      "sourceColumn": "ssn",
      "operationType": "encrypt",
      "keyId": "default",
      "algorithm": "aes-256-gcm",
      "enabled": true
    }
  ]
}
```

**响应示例**:
```json
{
  "code": 0,
  "message": "success",
  "data": {
    "valid": true,
    "message": "all mappings are valid",
    "count": 2
  }
}
```

---

### 监控指标接口

#### 30. 运行时指标

获取服务运行时指标，包括请求总量、错误率、各端点统计等。

- **Method**: `GET`
- **Path**: `/api/v1/metrics`

**请求参数**: 无

**响应示例**:
```json
{
  "uptime": "1h30m25s",
  "requests_total": 1520,
  "errors_total": 12,
  "error_rate_percent": 0.79,
  "request_duration_mean_ms": 15.3,
  "request_duration_p50_ms": 10.0,
  "request_duration_p99_ms": 45.0,
  "endpoints": [
    {
      "method": "POST",
      "path": "/api/v1/mask",
      "count": 800,
      "errors": 5,
      "avg_ms": 12.5,
      "last_time": "2026-08-27T10:30:00Z",
      "error_rate_percent": 0.62
    }
  ],
  "custom_metrics": {
    "requests_total": 1520,
    "errors_total": 12
  }
}
```

---

### 静态页面

服务同时提供前端页面：

- **Method**: `GET`
- **Path**: `/static/index.html`

提供 Web 界面进行脱敏、加密、批量处理等操作。

---

## 本地运行

### 环境要求

- Go 1.22 或更高版本
- 操作系统：Linux / macOS / Windows

### 运行步骤

```bash
# 1. 进入项目目录
cd privacy-mask

# 2. （可选）创建或修改配置文件 config.json
# 默认配置即可直接运行

# 3. 启动服务
go run ./cmd/server

# 4. 验证服务启动
# 健康检查
curl http://localhost:8080/api/v1/health

# 5. 访问前端页面
# 浏览器打开 http://localhost:8080/static/index.html
```

### 环境变量

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| APP_PORT | 服务端口 | 8080 |
| APP_HOST | 监听地址 | 0.0.0.0 |
| APP_LOG_LEVEL | 日志级别 | info |
| APP_CONFIG | 配置文件路径 | ./config.json |
| APP_BASE_DIR | 数据存储目录 | ./data |
| APP_MAX_UPLOAD_SIZE | 最大上传字节数 | 52428800 |
| APP_RATE_LIMIT | 每分钟限流 | 100 |

---

## Docker 构建与运行

### 使用构建脚本

```bash
# 赋予脚本执行权限
chmod +x build_benzhi_docker.sh

# 使用默认参数构建（镜像名=privacy-mask，标签=latest，平台=linux/amd64）
./build_benzhi_docker.sh

# 或自定义参数
./build_benzhi_docker.sh my-privacy-mask v1.0.0 linux/arm64
```

### 手动构建

```bash
# 构建 Docker 镜像
docker build -f benzhi.Dockerfile -t privacy-mask:latest .

# 运行容器
docker run -d -p 8080:8080 --name privacy-mask privacy-mask:latest

# 查看日志
docker logs -f privacy-mask

# 停止容器
docker stop privacy-mask

# 删除容器
docker rm privacy-mask
```

### 容器内操作

```bash
# 进入容器
docker exec -it privacy-mask bash

# 容器内可直接 go build / go run
cd /app
go build ./...
go run ./cmd/server
```

---

## 测试命令示例

### 健康检查

```bash
# 服务健康状态
curl http://localhost:8080/api/v1/health

# 就绪检查
curl http://localhost:8080/api/v1/health/ready
```

### 脱敏测试

```bash
# 单条脱敏
curl -X POST http://localhost:8080/api/v1/mask \
  -H "Content-Type: application/json" \
  -d '{
    "data": [
      {
        "columns": ["phone", "email", "id_card"],
        "values": {
          "phone": "13812345678",
          "email": "test@example.com",
          "id_card": "110101199001011234"
        }
      }
    ],
    "columnConfigs": [
      {"column": "phone", "maskType": "phone"},
      {"column": "email", "maskType": "email"},
      {"column": "id_card", "maskType": "idcard"}
    ]
  }'
```

### 加密/解密测试

```bash
# 生成密钥
curl -X POST http://localhost:8080/api/v1/crypto/keys \
  -H "Content-Type: application/json" \
  -d '{"algorithm": "aes-256", "description": "测试密钥"}'

# 数据加密
curl -X POST http://localhost:8080/api/v1/crypto/encrypt \
  -H "Content-Type: application/json" \
  -d '{"plaintext": "敏感数据内容", "keyId": "default"}'

# 数据解密
curl -X POST http://localhost:8080/api/v1/crypto/decrypt \
  -H "Content-Type: application/json" \
  -d '{"ciphertext": "上次返回的密文", "keyId": "default"}'
```

### 批量处理测试

```bash
# 上传 CSV 文件
curl -X POST http://localhost:8080/api/v1/batch/upload \
  -F "file=@test_data.csv"

# 发起批量处理
curl -X POST http://localhost:8080/api/v1/batch/process \
  -H "Content-Type: application/json" \
  -d '{
    "fileId": "file-xxx",
    "operationType": "mask",
    "columnMappings": [
      {"sourceColumn": "phone", "operationType": "mask", "maskType": "phone"},
      {"sourceColumn": "email", "operationType": "mask", "maskType": "email"}
    ]
  }'

# 查询任务状态
curl http://localhost:8080/api/v1/batch/jobs/job-xxx

# 预览文件
curl http://localhost:8080/api/v1/batch/files/file-xxx/preview?limit=5
```

### 日志查询测试

```bash
# 查询日志列表
curl "http://localhost:8080/api/v1/logs?page=1&pageSize=10"

# 按操作类型筛选
curl "http://localhost:8080/api/v1/logs?operationType=mask&page=1&pageSize=5"

# 日志统计
curl "http://localhost:8080/api/v1/logs/statistics"

# 导出日志（JSON 格式）
curl "http://localhost:8080/api/v1/logs/export?format=json" -o logs.json

# 导出日志（CSV 格式）
curl "http://localhost:8080/api/v1/logs/export?format=csv" -o logs.csv
```

### 字段检测测试

```bash
# 检测字段类型
curl -X POST http://localhost:8080/api/v1/fields/detect \
  -H "Content-Type: application/json" \
  -d '{
    "headers": ["phone", "email", "id_card", "name"],
    "sampleData": [
      ["13812345678", "test@example.com", "110101199001011234", "张三"]
    ]
  }'

# 验证列映射
curl -X POST http://localhost:8080/api/v1/fields/validate \
  -H "Content-Type: application/json" \
  -d '{
    "mappings": [
      {"sourceColumn": "phone", "operationType": "mask", "maskType": "phone"}
    ]
  }'
```

### 监控指标

```bash
# 获取运行时指标
curl http://localhost:8080/api/v1/metrics
```

### 其他操作

```bash
# 查询脱敏规则列表
curl http://localhost:8080/api/v1/mask/rules

# 创建自定义脱敏规则
curl -X POST http://localhost:8080/api/v1/mask/rules \
  -H "Content-Type: application/json" \
  -d '{"name": "银行卡脱敏", "maskType": "bankcard_custom", "keepHead": 4, "keepTail": 4}'

# 查询密钥列表
curl http://localhost:8080/api/v1/crypto/keys

# 密钥轮换
curl -X PUT http://localhost:8080/api/v1/crypto/keys/{key_id}/rotate
```

---

## 配置说明

配置文件为 `config.json`，支持以下配置项：

```json
{
  "server": {
    "port": 8080,
    "readTimeout": 60,
    "writeTimeout": 60,
    "idleTimeout": 120,
    "host": "0.0.0.0"
  },
  "log": {
    "level": "info",
    "output": "stdout",
    "showSource": true,
    "file": "",
    "maxSize": 100,
    "maxBackups": 5
  },
  "storage": {
    "baseDir": "./data",
    "maxFileSize": 10485760,
    "allowedFormats": ["csv", "json", "xlsx"],
    "tempDir": "./data/temp",
    "keyDir": "./data/keys",
    "resultDir": "./data/results"
  },
  "security": {
    "maxUploadSize": 52428800,
    "rateLimitPerMinute": 100,
    "apiKey": "",
    "enableAuth": false,
    "tokenExpireMin": 60
  },
  "feature": {
    "enableEncryption": true,
    "enableBatch": true,
    "enablePreview": true,
    "enableMasking": true,
    "enableKeyRotation": true
  },
  "version": "1.0.0",
  "appName": "privacy-mask"
}
```

---

## 技术栈

- **语言**: Go 1.22
- **依赖**: 纯标准库，零第三方依赖
- **网络**: `net/http`（自研路由器，支持分组、中间件、参数提取）
- **加密**: `crypto/aes`、`crypto/cipher`、`crypto/rand`
- **序列化**: `encoding/json`、`encoding/csv`
- **并发**: `sync`（RWMutex、WaitGroup、atomic）、`context`
- **日志**: 自研结构化日志（支持 stdout / 文件输出）
- **存储**: 内存存储（日志、文件、规则）+ JSON 文件持久化（密钥）

---

## License

本项目仅供教育和研究使用。