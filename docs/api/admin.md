# cclow 管理接口明细

协议约定见 [标准接口说明](README.md)。本清单与同目录 JSON 契约同步生成。

## GET /admin/v1/tenants/{tenant_id}/operations

List visible asynchronous operations

鉴权：管理员。

target_ref is the target Conversation ID. Scope constraints apply before pagination.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `kind` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |
| `target_ref` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/OperationPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/deliveries

List independent outcome deliveries

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `run_id` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `endpoint_id` | query | 否 | `{"type": "string"}` |
| `conversation_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/DeliveryPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}

Read safe delivery state and target summary

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `delivery_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Delivery"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}/attempts

List persisted send attempts

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `delivery_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/DeliveryAttemptPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}/redeliveries

Retry the original event without running the Agent

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `delivery_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": false,
  "content": {
    "application/json": {
      "schema": {
        "type": "object",
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/model-profiles

Create ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/ModelProfileWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/model-profiles

List ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ModelProfile"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}

Get ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}

Update ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "api_key_env": {
            "type": [
              "string",
              "null"
            ]
          },
          "context_window": {
            "type": [
              "integer",
              "null"
            ]
          },
          "endpoint": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "max_output_tokens": {
            "type": [
              "integer",
              "null"
            ]
          },
          "model_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "parameters": {
            "additionalProperties": {},
            "type": [
              "object",
              "null"
            ]
          },
          "protocol": {
            "type": [
              "string",
              "null"
            ]
          },
          "timeout_seconds": {
            "type": [
              "integer",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}

Retire ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/secrets

Create Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SecretWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Secret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/secrets

List Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Secret"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/secrets/{resource_id}

Get Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Secret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/secrets/{resource_id}

Update Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "$ref": "#/components/schemas/SecretUpdate"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Secret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/secrets/{resource_id}

Retire Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/environments

Create Environment

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/EnvironmentWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Environment"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/environments

List Environment

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Environment"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/environments/{resource_id}

Get Environment

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Environment"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/environments/{resource_id}

Update Environment

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "cli_env_refs": {
            "additionalProperties": {
              "type": "string"
            },
            "type": [
              "object",
              "null"
            ]
          },
          "cli_mounts": {
            "additionalProperties": {
              "type": "string"
            },
            "type": [
              "object",
              "null"
            ]
          },
          "cpu_millis": {
            "type": [
              "integer",
              "null"
            ]
          },
          "gid": {
            "type": [
              "integer",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "image": {
            "type": [
              "string",
              "null"
            ]
          },
          "memory_mib": {
            "type": [
              "integer",
              "null"
            ]
          },
          "network": {
            "type": [
              "string",
              "null"
            ]
          },
          "pids": {
            "type": [
              "integer",
              "null"
            ]
          },
          "timeout_seconds": {
            "type": [
              "integer",
              "null"
            ]
          },
          "uid": {
            "type": [
              "integer",
              "null"
            ]
          },
          "driver": {
            "type": "string",
            "enum": [
              "docker",
              "local"
            ],
            "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Environment"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/environments/{resource_id}

Retire Environment

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/cli-bindings

Create CLIBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIBindingWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/cli-bindings

List CLIBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/CLIBinding"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}

Get CLIBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}

Update CLIBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "command": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "env_refs": {
            "additionalProperties": {
              "type": "string"
            },
            "type": [
              "object",
              "null"
            ]
          },
          "environment_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "mounts": {
            "additionalProperties": {
              "type": "string"
            },
            "type": [
              "object",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}

Retire CLIBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/skills

Create Skill

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SkillWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/skills

List Skill

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Skill"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/skills/{resource_id}

Get Skill

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/skills/{resource_id}

Update Skill

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "alias": {
            "type": [
              "string",
              "null"
            ]
          },
          "override": {
            "type": [
              "boolean",
              "null"
            ]
          },
          "path": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/skills/{resource_id}

Retire Skill

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/mcp-servers

Create MCPServer

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/MCPServerWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/MCPServer"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/mcp-servers

List MCPServer

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/MCPServer"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}

Get MCPServer

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/MCPServer"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}

Update MCPServer

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "allowed_tools": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "bearer_token_env": {
            "type": [
              "string",
              "null"
            ]
          },
          "command": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "endpoint": {
            "type": [
              "string",
              "null"
            ]
          },
          "execution": {
            "additionalProperties": false,
            "properties": {
              "cli_env_refs": {
                "additionalProperties": {
                  "type": "string"
                },
                "type": "object"
              },
              "cli_mounts": {
                "additionalProperties": {
                  "type": "string"
                },
                "type": "object"
              },
              "cpu_millis": {
                "type": "integer"
              },
              "gid": {
                "type": "integer"
              },
              "image": {
                "type": "string"
              },
              "memory_mib": {
                "type": "integer"
              },
              "network": {
                "type": "string"
              },
              "pids": {
                "type": "integer"
              },
              "timeout_seconds": {
                "type": "integer"
              },
              "uid": {
                "type": "integer"
              },
              "driver": {
                "type": "string",
                "enum": [
                  "docker",
                  "local"
                ],
                "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
              }
            },
            "type": [
              "object",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "prompt_names": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "resource_uris": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "timeout_seconds": {
            "type": [
              "integer",
              "null"
            ]
          },
          "transport": {
            "type": [
              "string",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/MCPServer"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}

Retire MCPServer

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/knowledge-sources

Create KnowledgeSource

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/KnowledgeSourceWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/KnowledgeSource"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/knowledge-sources

List KnowledgeSource

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/KnowledgeSource"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}

Get KnowledgeSource

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/KnowledgeSource"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}

Update KnowledgeSource

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "api_key_env": {
            "type": [
              "string",
              "null"
            ]
          },
          "endpoint": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "source_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "timeout_seconds": {
            "type": [
              "integer",
              "null"
            ]
          },
          "top_k": {
            "type": [
              "integer",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/KnowledgeSource"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}

Retire KnowledgeSource

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/process-tools

Create ProcessTool

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/ProcessToolWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ProcessTool"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/process-tools

List ProcessTool

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ProcessTool"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}

Get ProcessTool

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ProcessTool"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}

Update ProcessTool

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "command": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "description": {
            "type": [
              "string",
              "null"
            ]
          },
          "environment_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "input_schema": {},
          "name": {
            "type": [
              "string",
              "null"
            ]
          },
          "output_schema": {}
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ProcessTool"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}

Retire ProcessTool

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/agents

Create AgentDefinition

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/AgentDefinitionWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AgentDefinition"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/agents

List AgentDefinition

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/AgentDefinition"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/agents/{resource_id}

Get AgentDefinition

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AgentDefinition"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/agents/{resource_id}

Update AgentDefinition

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "cli_binding_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "context": {
            "additionalProperties": false,
            "properties": {
              "keep_recent_tokens": {
                "type": "integer"
              },
              "max_compactions": {
                "type": "integer"
              },
              "max_summary_attempts": {
                "type": "integer"
              },
              "safety_tokens": {
                "type": "integer"
              },
              "summary_tokens": {
                "type": "integer"
              },
              "trigger_ratio": {
                "type": "number"
              }
            },
            "type": [
              "object",
              "null"
            ]
          },
          "environment_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "knowledge_source_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "max_attempts": {
            "type": [
              "integer",
              "null"
            ]
          },
          "max_run_seconds": {
            "type": [
              "integer",
              "null"
            ]
          },
          "max_steps": {
            "type": [
              "integer",
              "null"
            ]
          },
          "mcp_server_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "model_profile_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "process_tool_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "skill_names": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "summary_model_profile_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "system_prompt": {
            "type": [
              "string",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AgentDefinition"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/agents/{resource_id}

Retire AgentDefinition

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/channel-bindings

Create ChannelBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/ChannelBindingWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ChannelBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/channel-bindings

List ChannelBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ChannelBinding"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}

Get ChannelBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ChannelBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}

Update ChannelBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "agent_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "allowed_agent_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "allowed_output_ids": {
            "items": {
              "type": "string"
            },
            "type": [
              "array",
              "null"
            ]
          },
          "default_output_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "disabled": {
            "type": [
              "boolean",
              "null"
            ]
          },
          "feishu": {
            "additionalProperties": false,
            "properties": {
              "api_base": {
                "type": "string"
              },
              "app_id": {
                "type": "string"
              },
              "app_secret_env": {
                "type": "string"
              },
              "bot_open_id": {
                "type": "string"
              },
              "default_chat_id": {
                "type": "string"
              },
              "encrypt_key_env": {
                "type": "string"
              },
              "group_policy": {
                "type": "string"
              },
              "tenant_key": {
                "type": "string"
              },
              "verification_token_env": {
                "type": "string"
              }
            },
            "required": [
              "app_id",
              "app_secret_env",
              "verification_token_env"
            ],
            "type": [
              "object",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "kind": {
            "type": [
              "string",
              "null"
            ]
          },
          "webhook": {
            "additionalProperties": false,
            "properties": {
              "keys": {
                "additionalProperties": {
                  "type": "string"
                },
                "type": "object"
              }
            },
            "required": [
              "keys"
            ],
            "type": [
              "object",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ChannelBinding"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}

Retire ChannelBinding

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/webhook-endpoints

Create WebhookEndpoint

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/WebhookEndpointWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/WebhookEndpoint"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/webhook-endpoints

List WebhookEndpoint

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/WebhookEndpoint"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}

Get WebhookEndpoint

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/WebhookEndpoint"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}

Update WebhookEndpoint

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "disabled": {
            "type": [
              "boolean",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "max_attempts": {
            "type": [
              "integer",
              "null"
            ]
          },
          "signing_key_env": {
            "type": [
              "string",
              "null"
            ]
          },
          "signing_key_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "url": {
            "type": [
              "string",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/WebhookEndpoint"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}

Retire WebhookEndpoint

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}

Manage independent application tenant

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Tenant"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}

Manage independent application tenant

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "type": "object",
        "properties": {
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "name": {
            "type": [
              "string",
              "null"
            ]
          },
          "description": {
            "type": [
              "string",
              "null"
            ]
          },
          "enabled": {
            "type": [
              "boolean",
              "null"
            ]
          },
          "default_model_profile_id": {
            "type": [
              "string",
              "null"
            ]
          }
        },
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Tenant"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/validations

Validate current effective configuration

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "type": "object",
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "valid": {
              "const": true
            },
            "tenant_id": {
              "type": "string"
            },
            "checks": {
              "type": "array",
              "items": {
                "type": "string"
              }
            }
          }
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/revisions

Read safe immutable resource revisions

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/revisions/{revision_id}

Read safe immutable resource revisions

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `revision_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants

Manage independent application tenant

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/TenantWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Tenant"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants

Manage independent application tenant

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Tenant"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/access-keys

Issue purpose-scoped access key

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/AccessKeyCreate"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/IssuedAccessKey"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/access-keys

List access key metadata

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/AccessCredential"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/access-keys/{key_id}

Get access key metadata

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `key_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AccessCredential"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations

Rotate key preserving subject identity

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `key_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/AccessKeyRotation"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/IssuedAccessKey"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/revocations

Revoke key

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `key_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AccessCredential"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/openapi.json

Read platform API contract

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/model-attempts

Read bounded execution diagnostics

鉴权：管理员。

Requires tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ModelAttemptView"
              }
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/tool-invocations/{invocation_id}/logs

Read bounded execution diagnostics

鉴权：管理员。

Requires tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `offset` | query | 否 | `{"type": "integer", "minimum": 0, "default": 0}` |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `invocation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ToolLogPage"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/workspaces

Read bounded execution diagnostics

鉴权：管理员。

Requires tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Workspace"
              }
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/workspaces/{workspace_id}

Read bounded execution diagnostics

鉴权：管理员。

Requires tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `workspace_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Workspace"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/schedules

POST durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/ScheduleDefinition"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Schedule"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/schedules

GET durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `enabled` | query | 否 | `{"type": "boolean"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Schedule"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}

GET durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `schedule_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Schedule"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}

PATCH durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `schedule_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "agent_id": {
            "type": "string"
          },
          "binding_id": {
            "type": "string"
          },
          "conversation_policy": {
            "additionalProperties": false,
            "properties": {
              "conversation_id": {
                "type": "string"
              },
              "type": {
                "type": "string",
                "enum": [
                  "independent",
                  "existing"
                ],
                "default": "independent"
              }
            },
            "type": "object"
          },
          "delivery_endpoint_id": {
            "type": "string"
          },
          "enabled": {
            "type": "boolean",
            "default": true
          },
          "id": {
            "type": "string"
          },
          "input_template": {
            "additionalProperties": false,
            "properties": {
              "content": {
                "items": {
                  "additionalProperties": false,
                  "properties": {
                    "file_id": {
                      "type": "string"
                    },
                    "text": {
                      "type": "string"
                    },
                    "type": {
                      "type": "string"
                    }
                  },
                  "required": [
                    "type"
                  ],
                  "type": "object"
                },
                "type": "array"
              }
            },
            "required": [
              "content"
            ],
            "type": "object"
          },
          "metadata": {
            "additionalProperties": {},
            "type": "object"
          },
          "misfire_policy": {
            "type": "string",
            "enum": [
              "coalesce",
              "skip"
            ],
            "default": "coalesce"
          },
          "name": {
            "type": "string"
          },
          "overlap_policy": {
            "type": "string",
            "enum": [
              "skip"
            ],
            "default": "skip"
          },
          "timezone": {
            "type": "string",
            "default": "Asia/Shanghai"
          },
          "trigger": {
            "additionalProperties": false,
            "properties": {
              "expression": {
                "type": "string"
              },
              "interval_seconds": {
                "type": "integer"
              },
              "type": {
                "type": "string",
                "enum": [
                  "cron",
                  "interval"
                ]
              }
            },
            "required": [
              "type"
            ],
            "type": "object",
            "oneOf": [
              {
                "properties": {
                  "type": {
                    "const": "cron"
                  }
                },
                "required": [
                  "expression"
                ]
              },
              {
                "properties": {
                  "type": {
                    "const": "interval"
                  }
                },
                "required": [
                  "interval_seconds"
                ]
              }
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Schedule"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}

DELETE durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `schedule_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}/triggers

POST durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `schedule_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "type": "object",
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminRunView"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}/firings

GET durable schedule

鉴权：管理员。

Requires tenant_config purpose. Standard five-field cron or bounded seconds interval, IANA timezone. Persistent firing + Run + next occurrence commit together. Missed regular points coalesce once (earliest pending point recorded) or skip; manual trigger honors enabled/overlap/capacity and does not change next_run_at.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `schedule_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ScheduleFiring"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/runs/{run_id}/resolutions

Explicitly reconcile uncertain tool execution

鉴权：管理员。

Requires tenant_config purpose. Needs current public Run ETag. The returned Operation records the already-committed disposition; referenced Run may still be queued/running. No external effect occurs inside this transaction. Cancellation intent prevents retry; paused wall time is excluded, active-time/model-step budgets are retained.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/ResolutionCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Disposition committed; observe referenced Run",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/resolutions

Read disposition audit history

鉴权：管理员。

Requires tenant_config purpose; private invocation snapshots/result bodies are omitted.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Audit history",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/Resolution"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}/checks

Check model-profiles

鉴权：管理员。

Requires unrestricted tenant_config purpose. Minimal inference, optionally observe a tool call without executing it. May incur model cost. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/environments/{resource_id}/checks

Check environments

鉴权：管理员。

Requires unrestricted tenant_config purpose. Fixed isolated non-root/read-only probe with CLI credentials and mounts removed. Does not invoke business commands. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}/checks

Check mcp-servers

鉴权：管理员。

Requires unrestricted tenant_config purpose. Initialize and discover declarations only; no business tools/resources/prompts invoked. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}/checks

Check knowledge-sources

鉴权：管理员。

Requires unrestricted tenant_config purpose. Read-only source-scoped search, top_k=1; returns safe source references, no indexing. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}/checks

Check channel-bindings

鉴权：管理员。

Requires unrestricted tenant_config purpose. Webhook credential/config validation or Feishu tenant-token fetch; never sends a chat message. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/skills/{resource_id}/refreshes

Refresh Skill

鉴权：管理员。

Requires unrestricted tenant_config purpose. Immutable package/content version and file manifest refresh; never executes bundled code. Durable leased Operation; poll /v1/operations/{id}, cancellation supported. Crash recovery is bounded to three claims and may repeat the read-only probe.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durable check accepted",
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "400": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem; 429 includes Retry-After",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}/tools

Read cached discovered MCP declarations

鉴权：管理员。

Requires unrestricted tenant_config purpose. No network discovery on GET. Submit a check first; returns 404 before first successful discovery. Cursor binds to cache revision, stale reports changed resource definition.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Cached declarations",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ToolDefinition"
              }
            },
            "resource_revision": {
              "type": "string"
            },
            "discovered_at": {
              "type": "string",
              "format": "date-time"
            },
            "stale": {
              "type": "boolean"
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "resource_revision",
            "discovered_at",
            "stale",
            "has_more"
          ]
        }
      }
    }
  },
  "404": {
    "description": "Resource or successful discovery unavailable",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /metrics

Operator status gauges

鉴权：管理员。

Requires platform credential. Aggregated run/delivery/check status counts, no tenant labels or user payloads. Not an accounting ledger.

返回定义：

```json
{
  "200": {
    "description": "Prometheus text format",
    "content": {
      "text/plain": {
        "schema": {
          "type": "string"
        }
      }
    }
  },
  "401": {
    "description": "Authentication required"
  },
  "403": {
    "description": "Platform purpose required"
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations

List allowed conversations

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |
| `external_context_key` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ConversationPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}

Get conversation

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminConversationView"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "304": {
    "description": "ETag unchanged"
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/messages

Committed messages in ascending sequence

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/MessagePage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/snapshot

Consistent conversation snapshot

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Snapshot"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/runs

List allowed runs

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `conversation_id` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/RunPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/runs/{run_id}

Get run

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminRunView"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "304": {
    "description": "ETag unchanged"
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/runs/{run_id}/cancellations

Request cancellation

鉴权：管理员。

Terminal results are preserved. No external side effect rollback is promised.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": false,
  "content": {
    "application/json": {
      "schema": {
        "type": "object",
        "properties": {},
        "required": [],
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminRunView"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "Resource URL, returned for created conversations and submitted runs."
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/events

Replay durable facts in sequence

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `after_event_id` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/EventPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/events/stream

Replay facts and observe live progress

鉴权：管理员。

Durable IDs are conversation_id:seq (seq serialized as decimal string). Transient deltas and stream.ready/error controls have no ID. Resume only from the last durable ID; reconcile snapshot after reconnect. Slow clients reconnect; disconnect does not cancel the run. Transient progress is best effort and can precede replayed facts. Reverse proxies must disable buffering. Send Authorization: Bearer in headers; browser clients should use fetch streaming when custom authorization headers are needed. Cursor is exclusive; query/header cursors must agree. Invalid or unauthorized requests return problem JSON before opening the stream. Heartbeats are comments approximately every 10 seconds. The stream remains open after a run finishes because it belongs to the conversation. Ignore unknown event types; transient frames must not inherit a durable ID from the previous frame. See docs/http-sse-integration.md.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `after_event_id` | query | 否 | `{"type": "string"}` |
| `Last-Event-ID` | header | 否 | `{"type": "string"}` |
| `Accept` | header | 否 | `{"type": "string", "const": "text/event-stream"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "text/event-stream": {
        "schema": {
          "type": "string"
        }
      }
    },
    "headers": {
      "X-Accel-Buffering": {
        "schema": {
          "type": "string",
          "const": "no"
        },
        "description": "Disable compatible reverse proxy buffering."
      },
      "Cache-Control": {
        "schema": {
          "type": "string",
          "const": "no-store"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/artifacts

List visible artifacts

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `conversation_id` | query | 否 | `{"type": "string"}` |
| `run_id` | query | 否 | `{"type": "string"}` |
| `media_type` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ArtifactPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/artifacts/{artifact_id}

Artifact metadata

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `artifact_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminArtifactView"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/artifacts/{artifact_id}/content

Download immutable artifact

鉴权：管理员。

Authenticated attachment; single byte ranges including suffix ranges. Ownership and credential Agent/Binding constraints apply. No host path or public permanent URL is exposed.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Range` | header | 否 | `{"type": "string"}` |
| `If-Range` | header | 否 | `{"type": "string"}` |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `artifact_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Immutable bytes",
    "content": {
      "application/octet-stream": {
        "schema": {
          "type": "string",
          "format": "binary"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "206": {
    "description": "Partial content; Content-Range and Accept-Ranges: bytes",
    "content": {
      "application/octet-stream": {
        "schema": {
          "type": "string",
          "format": "binary"
        }
      }
    }
  },
  "304": {
    "description": "ETag unchanged"
  },
  "416": {
    "description": "Unsatisfiable/multiple range",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/compactions

List immutable summary checkpoints without deleting original history

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CompactionPage"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/compactions/{compaction_id}

Get committed summary and coverage boundary

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `compaction_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Compaction"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/operations/{operation_id}

Get operation state and result

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `operation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "304": {
    "description": "Unchanged ETag"
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/operations/{operation_id}/cancellations

Cancel a supported operation without deleting committed history

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `operation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": false,
  "content": {
    "application/json": {
      "schema": {
        "type": "object",
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  },
  "default": {
    "description": "RFC 9457 problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/files

Read or cancel scoped input files

鉴权：管理员。

Lists visible ready and uploading file metadata; no host paths or internal blob identities. Uploading reservations may be retried with original request identity or deleted.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/AdminInputFileView"
              }
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/files/{file_id}

Read or cancel scoped input files

鉴权：管理员。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `file_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminInputFileView"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/files/{file_id}/content

Read or cancel scoped input files

鉴权：管理员。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `file_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Range` | header | 否 | `{"type": "string"}` |
| `If-Range` | header | 否 | `{"type": "string"}` |
| `If-None-Match` | header | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/octet-stream": {
        "schema": {
          "type": "string",
          "format": "binary"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "File is still uploading; retry original upload",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "206": {
    "description": "Single byte range; Content-Range and Accept-Ranges headers."
  },
  "304": {
    "description": "Unchanged after authorization."
  },
  "416": {
    "description": "Unsatisfiable/unsupported range; Content-Range: bytes */size."
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/tool-invocations

Read bounded execution diagnostics

鉴权：管理员。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/ToolInvocationView"
              }
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/tool-invocations/{invocation_id}

Read bounded execution diagnostics

鉴权：管理员。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `invocation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ToolInvocationView"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/model-profiles

List ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/PlatformModelProfile"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/model-profiles

Create ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/PlatformModelProfileWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/model-profiles/{resource_id}

Get ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/model-profiles/{resource_id}

Update ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "additionalProperties": false,
        "properties": {
          "api_key_env": {
            "type": [
              "string",
              "null"
            ]
          },
          "context_window": {
            "type": [
              "integer",
              "null"
            ]
          },
          "endpoint": {
            "type": [
              "string",
              "null"
            ]
          },
          "id": {
            "type": [
              "string",
              "null"
            ]
          },
          "max_output_tokens": {
            "type": [
              "integer",
              "null"
            ]
          },
          "model_id": {
            "type": [
              "string",
              "null"
            ]
          },
          "parameters": {
            "additionalProperties": {},
            "type": [
              "object",
              "null"
            ]
          },
          "protocol": {
            "type": [
              "string",
              "null"
            ]
          },
          "timeout_seconds": {
            "type": [
              "integer",
              "null"
            ]
          }
        },
        "type": "object"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformModelProfile"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/model-profiles/{resource_id}

Retire ModelProfile

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/secrets

List Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/PlatformSecret"
              }
            },
            "next_cursor": {
              "type": "string"
            },
            "has_more": {
              "type": "boolean"
            }
          },
          "required": [
            "items"
          ]
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## POST /admin/v1/secrets

Create Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/PlatformSecretWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSecret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/secrets/{resource_id}

Get Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSecret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## PATCH /admin/v1/secrets/{resource_id}

Update Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "$ref": "#/components/schemas/PlatformSecretUpdate"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSecret"
        }
      }
    }
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/secrets/{resource_id}

Retire Secret

鉴权：管理员。

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  },
  "400": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "Problem",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  }
}
```

## GET /admin/v1/info

管理能力与部署启用的执行模式

鉴权：管理员。

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminInfo"
        }
      }
    }
  }
}
```

## GET /admin/v1/tenants/{tenant_id}/available-models

列出项目可选公共/自建模型（scope 明确）

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/AvailableModel"
              }
            },
            "has_more": {
              "type": "boolean"
            },
            "next_cursor": {
              "type": "string"
            }
          },
          "required": [
            "items",
            "has_more"
          ]
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/available-models/{scope}/{model_id}/checks

在项目上下文异步检查指定来源的模型

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `scope` | path | 是 | `{"type": "string", "minLength": 1}` |
| `model_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CheckCommand"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Operation"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/debug/conversations

创建管理专属调试会话

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CreateDebugConversation"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminConversationView"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/debug/conversations/{conversation_id}/runs

仅向管理调试会话提交输入

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CreateDebugRun"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminRunView"
        }
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/debug/files

上传本调试会话的输入文件

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "multipart/form-data": {
      "schema": {
        "type": "object",
        "properties": {
          "file": {
            "type": "string",
            "format": "binary"
          },
          "conversation_id": {
            "type": "string"
          }
        },
        "required": [
          "file",
          "conversation_id"
        ],
        "additionalProperties": false
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/AdminInputFileView"
        }
      }
    }
  }
}
```

## DELETE /admin/v1/tenants/{tenant_id}/debug/files/{file_id}

删除未被引用的调试文件

鉴权：管理员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `file_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

返回定义：

```json
{
  "204": {
    "description": "Success"
  }
}
```

# 数据结构

## Principal

```json
{
  "type": "object",
  "properties": {
    "tenant_id": {
      "type": "string"
    },
    "subject_type": {
      "const": "application"
    },
    "subject_id": {
      "type": "string"
    },
    "user_id": {
      "type": "string"
    }
  },
  "required": [
    "tenant_id",
    "subject_type",
    "subject_id"
  ],
  "additionalProperties": false
}
```

## Message

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "role": {
      "type": "string"
    },
    "seq": {
      "type": "string"
    },
    "tool_call_id": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "content": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/ContentBlock"
      }
    },
    "tool_calls": {
      "type": "array",
      "items": {
        "type": "object"
      }
    }
  },
  "required": [
    "id",
    "conversation_id",
    "run_id",
    "role",
    "seq",
    "content",
    "created_at"
  ],
  "additionalProperties": false
}
```

## Event

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "type": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "seq": {
      "type": "string",
      "pattern": "^[0-9]+$",
      "description": "Monotonic conversation sequence encoded as a decimal string; do not convert to a JavaScript Number."
    },
    "occurred_at": {
      "type": "string"
    },
    "schema_version": {
      "type": "integer"
    },
    "data": {
      "type": "object"
    }
  },
  "required": [
    "schema_version",
    "id",
    "type",
    "conversation_id",
    "seq",
    "occurred_at",
    "data"
  ],
  "additionalProperties": false,
  "description": "Durable conversation event. SSE event name equals type; SSE id equals id. data is the type-specific payload, not an additional event envelope. Unknown event types may be added compatibly."
}
```

## ContentBlock

```json
{
  "oneOf": [
    {
      "type": "object",
      "properties": {
        "type": {
          "const": "text"
        },
        "text": {
          "type": "string",
          "minLength": 1
        }
      },
      "required": [
        "type",
        "text"
      ],
      "additionalProperties": false
    },
    {
      "type": "object",
      "properties": {
        "type": {
          "const": "file_ref"
        },
        "file_id": {
          "type": "string",
          "pattern": "^file_[A-Za-z0-9_-]+$"
        }
      },
      "required": [
        "type",
        "file_id"
      ],
      "additionalProperties": false
    }
  ]
}
```

## Usage

```json
{
  "type": "object",
  "properties": {
    "input_tokens": {
      "type": "integer"
    },
    "output_tokens": {
      "type": "integer"
    },
    "total_tokens": {
      "type": "integer"
    }
  },
  "required": [
    "input_tokens",
    "output_tokens",
    "total_tokens"
  ],
  "additionalProperties": false
}
```

## Error

```json
{
  "type": "object",
  "properties": {
    "code": {
      "type": "string"
    },
    "message": {
      "type": "string"
    },
    "status": {
      "type": "integer"
    },
    "stage": {
      "type": "string"
    },
    "retryable": {
      "type": "boolean"
    }
  },
  "required": [
    "code",
    "message",
    "status",
    "retryable"
  ],
  "additionalProperties": false
}
```

## Problem

```json
{
  "type": "object",
  "properties": {
    "type": {
      "type": "string"
    },
    "title": {
      "type": "string"
    },
    "status": {
      "type": "integer"
    },
    "detail": {
      "type": "string"
    },
    "code": {
      "type": "string"
    },
    "request_id": {
      "type": "string"
    },
    "stage": {
      "type": "string"
    },
    "retryable": {
      "type": "boolean"
    }
  },
  "required": [
    "type",
    "title",
    "status",
    "detail",
    "code",
    "request_id",
    "retryable"
  ],
  "additionalProperties": false
}
```

## Input

```json
{
  "type": "object",
  "properties": {
    "content": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/ContentBlock"
      }
    }
  },
  "required": [
    "content"
  ],
  "additionalProperties": false
}
```

## ConversationPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/AdminConversationView"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## RunPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/AdminRunView"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## MessagePage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Message"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## EventPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Event"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_after_event_id": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more",
    "next_after_event_id"
  ],
  "additionalProperties": false
}
```

## Snapshot

```json
{
  "type": "object",
  "properties": {
    "conversation": {
      "$ref": "#/components/schemas/AdminConversationView"
    },
    "messages": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Message"
      }
    },
    "pending_runs": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/AdminRunView"
      }
    },
    "up_to_seq": {
      "type": "string"
    },
    "last_event_id": {
      "type": "string"
    }
  },
  "required": [
    "conversation",
    "messages",
    "pending_runs",
    "up_to_seq",
    "last_event_id"
  ],
  "additionalProperties": false
}
```

## ArtifactPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/AdminArtifactView"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## Compaction

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "summary": {
      "type": "string"
    },
    "covered_until_seq": {
      "type": "string"
    },
    "first_kept_seq": {
      "type": "string"
    },
    "base_compaction_id": {
      "type": "string"
    },
    "source_config_version": {
      "type": "string"
    },
    "model_attempt_id": {
      "type": "string"
    },
    "strategy_version": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "usage": {
      "$ref": "#/components/schemas/Usage"
    },
    "estimated_input_tokens": {
      "type": "integer"
    },
    "estimated_summary_tokens": {
      "type": "integer"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "conversation_id",
    "run_id",
    "summary",
    "covered_until_seq",
    "first_kept_seq",
    "source_config_version",
    "model_attempt_id",
    "strategy_version",
    "usage",
    "created_at"
  ],
  "additionalProperties": false
}
```

## Operation

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "kind": {
      "type": "string"
    },
    "target_ref": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "focus": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "started_at": {
      "type": "string"
    },
    "finished_at": {
      "type": "string"
    },
    "initiated_by": {
      "$ref": "#/components/schemas/Principal"
    },
    "error": {
      "$ref": "#/components/schemas/Error"
    },
    "result": {
      "type": "object",
      "description": "Committed compaction boundary or redelivery event/delivery IDs; successful maintenance may report no_op=true."
    }
  },
  "required": [
    "id",
    "tenant_id",
    "conversation_id",
    "agent_id",
    "binding_id",
    "run_id",
    "kind",
    "target_ref",
    "status",
    "initiated_by",
    "created_at"
  ],
  "additionalProperties": false,
  "description": "Compaction, delivery redelivery, explicit reconciliation or durable resource check/Skill refresh. Check/refresh results require unrestricted tenant_config access, even for direct GET by ID."
}
```

## CompactionPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Compaction"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## OperationPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Operation"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## Delivery

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "agent_id": {
      "type": "string"
    },
    "endpoint_id": {
      "type": "string"
    },
    "target_kind": {
      "type": "string"
    },
    "target_summary": {
      "type": "string"
    },
    "event_id": {
      "type": "string"
    },
    "event_type": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "updated_at": {
      "type": "string"
    },
    "next_attempt_at": {
      "type": "string"
    },
    "finished_at": {
      "type": "string"
    },
    "attempts": {
      "type": "integer"
    },
    "consecutive_failures": {
      "type": "integer"
    },
    "next_part": {
      "type": "integer"
    },
    "part_count": {
      "type": "integer"
    },
    "error": {
      "$ref": "#/components/schemas/Error"
    },
    "remote_ids": {
      "type": "array",
      "items": {
        "type": "string"
      }
    }
  },
  "required": [
    "id",
    "tenant_id",
    "conversation_id",
    "run_id",
    "binding_id",
    "agent_id",
    "target_kind",
    "target_summary",
    "event_id",
    "event_type",
    "status",
    "attempts",
    "consecutive_failures",
    "next_part",
    "part_count",
    "created_at",
    "updated_at"
  ],
  "additionalProperties": false
}
```

## DeliveryAttempt

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "delivery_id": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "remote_id": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "finished_at": {
      "type": "string"
    },
    "part": {
      "type": "integer"
    },
    "number": {
      "type": "integer"
    },
    "http_status": {
      "type": "integer"
    },
    "error": {
      "$ref": "#/components/schemas/Error"
    }
  },
  "required": [
    "id",
    "delivery_id",
    "part",
    "number",
    "status",
    "created_at"
  ],
  "additionalProperties": false
}
```

## DeliveryPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Delivery"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## DeliveryAttemptPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/DeliveryAttempt"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false
}
```

## AccessCredential

```json
{
  "additionalProperties": false,
  "properties": {
    "allowed_agent_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ]
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "expires_at": {
      "format": "date-time",
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "purpose": {
      "enum": [
        "app_runtime"
      ]
    },
    "revoked_at": {
      "format": "date-time",
      "type": "string"
    },
    "rotated_from": {
      "type": "string"
    },
    "subject_id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "subject_id",
    "purpose",
    "allowed_agent_ids",
    "created_at"
  ],
  "type": "object"
}
```

## AgentDefinitionWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "cli_binding_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "context": {
      "additionalProperties": false,
      "properties": {
        "keep_recent_tokens": {
          "type": "integer"
        },
        "max_compactions": {
          "type": "integer"
        },
        "max_summary_attempts": {
          "type": "integer"
        },
        "safety_tokens": {
          "type": "integer"
        },
        "summary_tokens": {
          "type": "integer"
        },
        "trigger_ratio": {
          "type": "number"
        }
      },
      "type": "object"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "knowledge_source_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "max_attempts": {
      "type": "integer"
    },
    "max_run_seconds": {
      "type": "integer"
    },
    "max_steps": {
      "type": "integer"
    },
    "mcp_server_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "process_tool_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "skill_names": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部，[] 为禁用，列表为指定 Skill。"
    },
    "system_prompt": {
      "type": "string"
    },
    "model_ref": {
      "$ref": "#/components/schemas/ModelRef"
    },
    "summary_model_ref": {
      "$ref": "#/components/schemas/ModelRef"
    }
  },
  "required": [
    "model_ref"
  ],
  "type": "object"
}
```

## AgentDefinition

```json
{
  "additionalProperties": false,
  "properties": {
    "cli_binding_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "context": {
      "additionalProperties": false,
      "properties": {
        "keep_recent_tokens": {
          "type": "integer"
        },
        "max_compactions": {
          "type": "integer"
        },
        "max_summary_attempts": {
          "type": "integer"
        },
        "safety_tokens": {
          "type": "integer"
        },
        "summary_tokens": {
          "type": "integer"
        },
        "trigger_ratio": {
          "type": "number"
        }
      },
      "type": "object"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "knowledge_source_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "max_attempts": {
      "type": "integer"
    },
    "max_run_seconds": {
      "type": "integer"
    },
    "max_steps": {
      "type": "integer"
    },
    "mcp_server_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "process_tool_ids": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部项目来源，[] 为禁用，非空数组为指定来源。"
    },
    "skill_names": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部，[] 为禁用，列表为指定 Skill。"
    },
    "system_prompt": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "model_ref": {
      "$ref": "#/components/schemas/ModelRef"
    },
    "summary_model_ref": {
      "$ref": "#/components/schemas/ModelRef"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## CLIBindingWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "env_refs": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "mounts": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    }
  },
  "required": [
    "environment_id",
    "command"
  ],
  "type": "object"
}
```

## CLIBinding

```json
{
  "additionalProperties": false,
  "properties": {
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "env_refs": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "mounts": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## ChannelBindingWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "allowed_agent_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "allowed_output_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "default_output_id": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    },
    "feishu": {
      "additionalProperties": false,
      "properties": {
        "api_base": {
          "type": "string"
        },
        "app_id": {
          "type": "string"
        },
        "app_secret_env": {
          "type": "string"
        },
        "bot_open_id": {
          "type": "string"
        },
        "default_chat_id": {
          "type": "string"
        },
        "encrypt_key_env": {
          "type": "string"
        },
        "group_policy": {
          "type": "string"
        },
        "tenant_key": {
          "type": "string"
        },
        "verification_token_env": {
          "type": "string"
        }
      },
      "required": [
        "app_id",
        "app_secret_env",
        "verification_token_env"
      ],
      "type": "object"
    },
    "id": {
      "type": "string"
    },
    "kind": {
      "type": "string"
    },
    "webhook": {
      "additionalProperties": false,
      "properties": {
        "keys": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        }
      },
      "required": [
        "keys"
      ],
      "type": "object"
    }
  },
  "required": [
    "kind",
    "agent_id"
  ],
  "type": "object"
}
```

## ChannelBinding

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "allowed_agent_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "allowed_output_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "default_output_id": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    },
    "feishu": {
      "additionalProperties": false,
      "properties": {
        "api_base": {
          "type": "string"
        },
        "app_id": {
          "type": "string"
        },
        "app_secret_env": {
          "type": "string"
        },
        "bot_open_id": {
          "type": "string"
        },
        "default_chat_id": {
          "type": "string"
        },
        "encrypt_key_env": {
          "type": "string"
        },
        "group_policy": {
          "type": "string"
        },
        "tenant_key": {
          "type": "string"
        },
        "verification_token_env": {
          "type": "string"
        }
      },
      "required": [
        "app_id",
        "app_secret_env",
        "verification_token_env"
      ],
      "type": "object"
    },
    "id": {
      "type": "string"
    },
    "kind": {
      "type": "string"
    },
    "webhook": {
      "additionalProperties": false,
      "properties": {
        "keys": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        }
      },
      "required": [
        "keys"
      ],
      "type": "object"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## EnvironmentWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "cli_env_refs": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "cli_mounts": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "cpu_millis": {
      "type": "integer"
    },
    "gid": {
      "type": "integer"
    },
    "id": {
      "type": "string"
    },
    "image": {
      "type": "string"
    },
    "memory_mib": {
      "type": "integer"
    },
    "network": {
      "type": "string"
    },
    "pids": {
      "type": "integer"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "uid": {
      "type": "integer"
    },
    "driver": {
      "type": "string",
      "enum": [
        "docker",
        "local"
      ],
      "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
    }
  },
  "type": "object"
}
```

## Environment

```json
{
  "additionalProperties": false,
  "properties": {
    "cli_env_refs": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "cli_mounts": {
      "additionalProperties": {
        "type": "string"
      },
      "type": "object"
    },
    "cpu_millis": {
      "type": "integer"
    },
    "gid": {
      "type": "integer"
    },
    "id": {
      "type": "string"
    },
    "image": {
      "type": "string"
    },
    "memory_mib": {
      "type": "integer"
    },
    "network": {
      "type": "string"
    },
    "pids": {
      "type": "integer"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "uid": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "driver": {
      "type": "string",
      "enum": [
        "docker",
        "local"
      ],
      "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## KnowledgeSourceWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "source_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "top_k": {
      "type": "integer"
    }
  },
  "required": [
    "endpoint",
    "source_ids"
  ],
  "type": "object"
}
```

## KnowledgeSource

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "source_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "top_k": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## MCPServerWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "allowed_tools": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部，[] 为禁用，列表为允许工具。"
    },
    "bearer_token_env": {
      "type": "string"
    },
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "endpoint": {
      "type": "string"
    },
    "execution": {
      "additionalProperties": false,
      "properties": {
        "cli_env_refs": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        },
        "cli_mounts": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        },
        "cpu_millis": {
          "type": "integer"
        },
        "gid": {
          "type": "integer"
        },
        "image": {
          "type": "string"
        },
        "memory_mib": {
          "type": "integer"
        },
        "network": {
          "type": "string"
        },
        "pids": {
          "type": "integer"
        },
        "timeout_seconds": {
          "type": "integer"
        },
        "uid": {
          "type": "integer"
        },
        "driver": {
          "type": "string",
          "enum": [
            "docker",
            "local"
          ],
          "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
        }
      },
      "type": "object"
    },
    "id": {
      "type": "string"
    },
    "prompt_names": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "resource_uris": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "transport": {
      "type": "string"
    }
  },
  "required": [
    "transport",
    "allowed_tools"
  ],
  "type": "object"
}
```

## MCPServer

```json
{
  "additionalProperties": false,
  "properties": {
    "allowed_tools": {
      "items": {
        "type": "string"
      },
      "type": [
        "array",
        "null"
      ],
      "description": "省略/null 为全部，[] 为禁用，列表为允许工具。"
    },
    "bearer_token_env": {
      "type": "string"
    },
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "endpoint": {
      "type": "string"
    },
    "execution": {
      "additionalProperties": false,
      "properties": {
        "cli_env_refs": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        },
        "cli_mounts": {
          "additionalProperties": {
            "type": "string"
          },
          "type": "object"
        },
        "cpu_millis": {
          "type": "integer"
        },
        "gid": {
          "type": "integer"
        },
        "image": {
          "type": "string"
        },
        "memory_mib": {
          "type": "integer"
        },
        "network": {
          "type": "string"
        },
        "pids": {
          "type": "integer"
        },
        "timeout_seconds": {
          "type": "integer"
        },
        "uid": {
          "type": "integer"
        },
        "driver": {
          "type": "string",
          "enum": [
            "docker",
            "local"
          ],
          "description": "Execution mode; omitted means docker. local requires explicit deployment opt-in and provides no OS tenant isolation."
        }
      },
      "type": "object"
    },
    "id": {
      "type": "string"
    },
    "prompt_names": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "resource_uris": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "transport": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## ModelProfileWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "context_window": {
      "type": "integer"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "max_output_tokens": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "parameters": {
      "additionalProperties": {},
      "type": "object"
    },
    "protocol": {
      "type": "string"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "credential_ref": {
      "$ref": "#/components/schemas/CredentialRef"
    },
    "disabled": {
      "type": "boolean"
    },
    "description": {
      "type": "string"
    }
  },
  "required": [
    "endpoint",
    "model_id"
  ],
  "type": "object",
  "anyOf": [
    {
      "required": [
        "credential_ref"
      ]
    },
    {
      "required": [
        "api_key_env"
      ]
    }
  ]
}
```

## ModelProfile

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "context_window": {
      "type": "integer"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "max_output_tokens": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "parameters": {
      "additionalProperties": {},
      "type": "object"
    },
    "protocol": {
      "type": "string"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "credential_ref": {
      "$ref": "#/components/schemas/CredentialRef"
    },
    "disabled": {
      "type": "boolean"
    },
    "description": {
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## ProcessToolWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "description": {
      "type": "string"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "input_schema": {},
    "name": {
      "type": "string"
    },
    "output_schema": {}
  },
  "required": [
    "name",
    "description",
    "input_schema",
    "command",
    "environment_id"
  ],
  "type": "object",
  "description": "Pinned container argv with object JSON stdin and one JSON stdout value (max 64 KiB), local schema references only. Execution/secret policy comes from same-tenant environment_id."
}
```

## ProcessTool

```json
{
  "additionalProperties": false,
  "properties": {
    "command": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "description": {
      "type": "string"
    },
    "environment_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "input_schema": {},
    "name": {
      "type": "string"
    },
    "output_schema": {},
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## SkillWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "alias": {
      "type": "string"
    },
    "override": {
      "type": "boolean"
    },
    "path": {
      "type": "string",
      "description": "Relative existing path inside data_root/tenant-resources/SHA256(tenant_id); symlinks and host paths are rejected."
    },
    "id": {
      "type": "string"
    }
  },
  "required": [
    "path"
  ],
  "type": "object"
}
```

## Skill

```json
{
  "additionalProperties": false,
  "properties": {
    "alias": {
      "type": "string"
    },
    "override": {
      "type": "boolean"
    },
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "source": {
      "type": "string",
      "enum": [
        "managed"
      ]
    },
    "content_version": {
      "type": "string"
    },
    "name": {
      "type": "string"
    },
    "description": {
      "type": "string"
    },
    "files": {
      "type": "object",
      "additionalProperties": {
        "type": "string"
      }
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## WebhookEndpointWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "disabled": {
      "type": "boolean"
    },
    "id": {
      "type": "string"
    },
    "max_attempts": {
      "type": "integer"
    },
    "signing_key_env": {
      "type": "string"
    },
    "signing_key_id": {
      "type": "string"
    },
    "url": {
      "type": "string"
    }
  },
  "required": [
    "url",
    "signing_key_id",
    "signing_key_env"
  ],
  "type": "object"
}
```

## WebhookEndpoint

```json
{
  "additionalProperties": false,
  "properties": {
    "disabled": {
      "type": "boolean"
    },
    "id": {
      "type": "string"
    },
    "max_attempts": {
      "type": "integer"
    },
    "signing_key_env": {
      "type": "string"
    },
    "signing_key_id": {
      "type": "string"
    },
    "url": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "revision_id",
    "version",
    "retired"
  ],
  "type": "object"
}
```

## TenantWrite

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "name": {
      "type": "string"
    },
    "description": {
      "type": "string"
    },
    "enabled": {
      "type": "boolean"
    },
    "default_model_profile_id": {
      "type": "string"
    },
    "default_max_steps": {
      "type": "integer",
      "minimum": 0,
      "maximum": 1000
    },
    "default_max_attempts": {
      "type": "integer",
      "minimum": 0,
      "maximum": 10
    },
    "default_max_run_seconds": {
      "type": "integer",
      "minimum": 0,
      "maximum": 86400
    },
    "default_context": {
      "additionalProperties": false,
      "properties": {
        "keep_recent_tokens": {
          "type": "integer"
        },
        "max_compactions": {
          "type": "integer"
        },
        "max_summary_attempts": {
          "type": "integer"
        },
        "safety_tokens": {
          "type": "integer"
        },
        "summary_tokens": {
          "type": "integer"
        },
        "trigger_ratio": {
          "type": "number"
        }
      },
      "type": "object"
    },
    "limits": {
      "$ref": "#/components/schemas/RuntimeLimits"
    }
  },
  "additionalProperties": false
}
```

## Tenant

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "name": {
      "type": "string"
    },
    "description": {
      "type": "string"
    },
    "enabled": {
      "type": "boolean"
    },
    "default_model_profile_id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "default_max_steps": {
      "type": "integer",
      "minimum": 0,
      "maximum": 1000
    },
    "default_max_attempts": {
      "type": "integer",
      "minimum": 0,
      "maximum": 10
    },
    "default_max_run_seconds": {
      "type": "integer",
      "minimum": 0,
      "maximum": 86400
    },
    "default_context": {
      "additionalProperties": false,
      "properties": {
        "keep_recent_tokens": {
          "type": "integer"
        },
        "max_compactions": {
          "type": "integer"
        },
        "max_summary_attempts": {
          "type": "integer"
        },
        "safety_tokens": {
          "type": "integer"
        },
        "summary_tokens": {
          "type": "integer"
        },
        "trigger_ratio": {
          "type": "number"
        }
      },
      "type": "object"
    },
    "limits": {
      "$ref": "#/components/schemas/RuntimeLimits"
    }
  },
  "additionalProperties": false
}
```

## SecretWrite

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "type": "string",
      "enum": [
        "model",
        "cli",
        "mcp",
        "retrieval",
        "channel",
        "webhook"
      ]
    },
    "value": {
      "type": "string",
      "minLength": 1,
      "maxLength": 65536,
      "writeOnly": true
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    }
  },
  "required": [
    "purpose",
    "value"
  ],
  "additionalProperties": false
}
```

## Secret

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "type": "string",
      "enum": [
        "model",
        "cli",
        "mcp",
        "retrieval",
        "channel",
        "webhook"
      ]
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "mask": {
      "type": "string"
    }
  },
  "additionalProperties": false
}
```

## IssuedAccessKey

```json
{
  "type": "object",
  "properties": {
    "credential": {
      "$ref": "#/components/schemas/AccessCredential"
    },
    "key": {
      "type": "string",
      "description": "Only issuance/rotation and their authenticated idempotent replay return plaintext; response is encrypted at rest."
    }
  },
  "required": [
    "credential",
    "key"
  ]
}
```

## ModelAttemptView

```json
{
  "additionalProperties": false,
  "properties": {
    "attempt_number": {
      "type": "integer"
    },
    "context_boundary": {
      "additionalProperties": false,
      "properties": {
        "base_compaction_id": {
          "type": "string"
        },
        "first_message_seq": {
          "type": "string"
        },
        "last_message_seq": {
          "type": "string"
        }
      },
      "type": "object"
    },
    "error_code": {
      "type": "string"
    },
    "finished_at": {
      "format": "date-time",
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "message_count": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "model_profile_id": {
      "type": "string"
    },
    "purpose": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "secret_version_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "started_at": {
      "format": "date-time",
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "tool_count": {
      "type": "integer"
    },
    "usage": {
      "additionalProperties": false,
      "properties": {
        "input_tokens": {
          "type": "integer"
        },
        "output_tokens": {
          "type": "integer"
        },
        "total_tokens": {
          "type": "integer"
        }
      },
      "required": [
        "input_tokens",
        "output_tokens",
        "total_tokens"
      ],
      "type": "object"
    }
  },
  "required": [
    "id",
    "run_id",
    "attempt_number",
    "status",
    "purpose",
    "model_profile_id",
    "model_id",
    "message_count",
    "tool_count",
    "usage",
    "secret_version_ids",
    "started_at"
  ],
  "type": "object"
}
```

## ToolInvocationView

```json
{
  "additionalProperties": false,
  "properties": {
    "attempt_history_limited": {
      "type": "boolean"
    },
    "attempt_id": {
      "type": "string"
    },
    "confirmation": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "execution_attempt_id": {
      "type": "string"
    },
    "execution_attempts": {
      "items": {
        "additionalProperties": false,
        "properties": {
          "authorization_resolution_id": {
            "type": "string"
          },
          "confirmation": {
            "type": "string"
          },
          "created_at": {
            "format": "date-time",
            "type": "string"
          },
          "id": {
            "type": "string"
          },
          "invocation_id": {
            "type": "string"
          },
          "result": {
            "additionalProperties": false,
            "properties": {
              "artifact_refs": {
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "canceled": {
                "type": "boolean"
              },
              "error_code": {
                "type": "string"
              },
              "exit_code": {
                "type": "integer"
              },
              "timed_out": {
                "type": "boolean"
              },
              "total_bytes": {
                "type": "integer"
              },
              "truncated": {
                "type": "boolean"
              }
            },
            "required": [
              "exit_code",
              "canceled",
              "timed_out",
              "truncated",
              "total_bytes",
              "artifact_refs"
            ],
            "type": "object"
          },
          "run_id": {
            "type": "string"
          },
          "start_authorized": {
            "type": "boolean"
          },
          "state": {
            "type": "string"
          },
          "updated_at": {
            "format": "date-time",
            "type": "string"
          }
        },
        "required": [
          "id",
          "invocation_id",
          "run_id",
          "state",
          "confirmation",
          "start_authorized",
          "created_at",
          "updated_at"
        ],
        "type": "object"
      },
      "type": "array"
    },
    "id": {
      "type": "string"
    },
    "result": {
      "additionalProperties": false,
      "properties": {
        "artifact_refs": {
          "items": {
            "type": "string"
          },
          "type": "array"
        },
        "canceled": {
          "type": "boolean"
        },
        "error_code": {
          "type": "string"
        },
        "exit_code": {
          "type": "integer"
        },
        "timed_out": {
          "type": "boolean"
        },
        "total_bytes": {
          "type": "integer"
        },
        "truncated": {
          "type": "boolean"
        }
      },
      "required": [
        "exit_code",
        "canceled",
        "timed_out",
        "truncated",
        "total_bytes",
        "artifact_refs"
      ],
      "type": "object"
    },
    "run_id": {
      "type": "string"
    },
    "start_authorized": {
      "type": "boolean"
    },
    "state": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "tool_call_id": {
      "type": "string"
    },
    "tool_name": {
      "type": "string"
    }
  },
  "required": [
    "execution_attempt_id",
    "id",
    "tenant_id",
    "run_id",
    "conversation_id",
    "attempt_id",
    "tool_call_id",
    "tool_name",
    "state",
    "confirmation",
    "start_authorized",
    "created_at"
  ],
  "type": "object"
}
```

## ToolLogPage

```json
{
  "additionalProperties": false,
  "properties": {
    "has_more": {
      "type": "boolean"
    },
    "items": {
      "items": {
        "additionalProperties": false,
        "properties": {
          "execution_attempt_id": {
            "type": "string"
          },
          "offset": {
            "type": "integer"
          },
          "result": {
            "additionalProperties": false,
            "properties": {
              "artifact_refs": {
                "items": {
                  "type": "string"
                },
                "type": "array"
              },
              "canceled": {
                "type": "boolean"
              },
              "error_code": {
                "type": "string"
              },
              "exit_code": {
                "type": "integer"
              },
              "timed_out": {
                "type": "boolean"
              },
              "total_bytes": {
                "type": "integer"
              },
              "truncated": {
                "type": "boolean"
              }
            },
            "required": [
              "exit_code",
              "canceled",
              "timed_out",
              "truncated",
              "total_bytes",
              "artifact_refs"
            ],
            "type": "object"
          },
          "timestamp": {
            "format": "date-time",
            "type": "string"
          },
          "type": {
            "type": "string"
          }
        },
        "required": [
          "offset",
          "timestamp",
          "type"
        ],
        "type": "object"
      },
      "type": "array"
    },
    "next_offset": {
      "type": "integer"
    }
  },
  "required": [
    "items",
    "next_offset",
    "has_more"
  ],
  "type": "object"
}
```

## Workspace

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "config_revision": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "storage": {
      "additionalProperties": false,
      "properties": {
        "file_count": {
          "type": "integer"
        },
        "logical_bytes": {
          "type": "integer"
        },
        "partial": {
          "type": "boolean"
        },
        "state": {
          "type": "string"
        }
      },
      "required": [
        "state",
        "file_count",
        "logical_bytes",
        "partial"
      ],
      "type": "object"
    },
    "tenant_id": {
      "type": "string"
    },
    "updated_at": {
      "format": "date-time",
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "conversation_id",
    "agent_id",
    "binding_id",
    "config_revision",
    "created_at",
    "updated_at"
  ],
  "type": "object"
}
```

## Schedule

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "conversation_policy": {
      "additionalProperties": false,
      "properties": {
        "conversation_id": {
          "type": "string"
        },
        "type": {
          "type": "string",
          "enum": [
            "independent",
            "existing"
          ],
          "default": "independent"
        }
      },
      "type": "object"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "delivery_endpoint_id": {
      "type": "string"
    },
    "enabled": {
      "type": "boolean",
      "default": true
    },
    "generation": {
      "type": "integer"
    },
    "id": {
      "type": "string"
    },
    "initiated_by": {
      "additionalProperties": false,
      "properties": {
        "subject_id": {
          "type": "string"
        },
        "subject_type": {
          "type": "string"
        },
        "tenant_id": {
          "type": "string"
        },
        "user_id": {
          "type": "string"
        }
      },
      "required": [
        "tenant_id",
        "subject_type",
        "subject_id"
      ],
      "type": "object"
    },
    "input_template": {
      "additionalProperties": false,
      "properties": {
        "content": {
          "items": {
            "additionalProperties": false,
            "properties": {
              "file_id": {
                "type": "string"
              },
              "text": {
                "type": "string"
              },
              "type": {
                "type": "string"
              }
            },
            "required": [
              "type"
            ],
            "type": "object"
          },
          "type": "array"
        }
      },
      "required": [
        "content"
      ],
      "type": "object"
    },
    "last_firing_id": {
      "type": "string"
    },
    "metadata": {
      "additionalProperties": {},
      "type": "object"
    },
    "misfire_policy": {
      "type": "string",
      "enum": [
        "coalesce",
        "skip"
      ],
      "default": "coalesce"
    },
    "name": {
      "type": "string"
    },
    "next_run_at": {
      "format": "date-time",
      "type": "string"
    },
    "overlap_policy": {
      "type": "string",
      "enum": [
        "skip"
      ],
      "default": "skip"
    },
    "retired": {
      "type": "boolean"
    },
    "tenant_id": {
      "type": "string"
    },
    "timezone": {
      "type": "string",
      "default": "Asia/Shanghai"
    },
    "trigger": {
      "additionalProperties": false,
      "properties": {
        "expression": {
          "type": "string"
        },
        "interval_seconds": {
          "type": "integer"
        },
        "type": {
          "type": "string",
          "enum": [
            "cron",
            "interval"
          ]
        }
      },
      "required": [
        "type"
      ],
      "type": "object",
      "oneOf": [
        {
          "properties": {
            "type": {
              "const": "cron"
            }
          },
          "required": [
            "expression"
          ]
        },
        {
          "properties": {
            "type": {
              "const": "interval"
            }
          },
          "required": [
            "interval_seconds"
          ]
        }
      ]
    },
    "updated_at": {
      "format": "date-time",
      "type": "string"
    },
    "version": {
      "type": "integer"
    }
  },
  "required": [
    "id",
    "trigger",
    "binding_id",
    "input_template",
    "enabled",
    "tenant_id",
    "version",
    "generation",
    "retired",
    "next_run_at",
    "initiated_by",
    "created_at",
    "updated_at"
  ],
  "type": "object"
}
```

## ScheduleDefinition

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "conversation_policy": {
      "additionalProperties": false,
      "properties": {
        "conversation_id": {
          "type": "string"
        },
        "type": {
          "type": "string",
          "enum": [
            "independent",
            "existing"
          ],
          "default": "independent"
        }
      },
      "type": "object"
    },
    "delivery_endpoint_id": {
      "type": "string"
    },
    "enabled": {
      "type": "boolean",
      "default": true
    },
    "id": {
      "type": "string"
    },
    "input_template": {
      "additionalProperties": false,
      "properties": {
        "content": {
          "items": {
            "additionalProperties": false,
            "properties": {
              "file_id": {
                "type": "string"
              },
              "text": {
                "type": "string"
              },
              "type": {
                "type": "string"
              }
            },
            "required": [
              "type"
            ],
            "type": "object"
          },
          "type": "array"
        }
      },
      "required": [
        "content"
      ],
      "type": "object"
    },
    "metadata": {
      "additionalProperties": {},
      "type": "object"
    },
    "misfire_policy": {
      "type": "string",
      "enum": [
        "coalesce",
        "skip"
      ],
      "default": "coalesce"
    },
    "name": {
      "type": "string"
    },
    "overlap_policy": {
      "type": "string",
      "enum": [
        "skip"
      ],
      "default": "skip"
    },
    "timezone": {
      "type": "string",
      "default": "Asia/Shanghai"
    },
    "trigger": {
      "additionalProperties": false,
      "properties": {
        "expression": {
          "type": "string"
        },
        "interval_seconds": {
          "type": "integer"
        },
        "type": {
          "type": "string",
          "enum": [
            "cron",
            "interval"
          ]
        }
      },
      "required": [
        "type"
      ],
      "type": "object",
      "oneOf": [
        {
          "properties": {
            "type": {
              "const": "cron"
            }
          },
          "required": [
            "expression"
          ]
        },
        {
          "properties": {
            "type": {
              "const": "interval"
            }
          },
          "required": [
            "interval_seconds"
          ]
        }
      ]
    }
  },
  "required": [
    "trigger",
    "binding_id",
    "input_template"
  ],
  "type": "object"
}
```

## ScheduleFiring

```json
{
  "additionalProperties": false,
  "properties": {
    "conversation_id": {
      "type": "string"
    },
    "error": {
      "additionalProperties": false,
      "properties": {
        "code": {
          "type": "string"
        },
        "message": {
          "type": "string"
        },
        "retryable": {
          "type": "boolean"
        },
        "stage": {
          "type": "string"
        },
        "status": {
          "type": "integer"
        }
      },
      "required": [
        "code",
        "message",
        "status",
        "retryable"
      ],
      "type": "object"
    },
    "id": {
      "type": "string"
    },
    "initiated_by": {
      "additionalProperties": false,
      "properties": {
        "subject_id": {
          "type": "string"
        },
        "subject_type": {
          "type": "string"
        },
        "tenant_id": {
          "type": "string"
        },
        "user_id": {
          "type": "string"
        }
      },
      "required": [
        "tenant_id",
        "subject_type",
        "subject_id"
      ],
      "type": "object"
    },
    "misfire": {
      "type": "boolean"
    },
    "occurred_at": {
      "format": "date-time",
      "type": "string"
    },
    "reason": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "schedule_id": {
      "type": "string"
    },
    "schedule_version": {
      "type": "integer"
    },
    "scheduled_for": {
      "format": "date-time",
      "type": "string",
      "description": "Only regular firings reserve this UTC occurrence. Manual firings do not consume a regular point."
    },
    "status": {
      "type": "string",
      "enum": [
        "submitted",
        "skipped",
        "failed"
      ]
    },
    "tenant_id": {
      "type": "string"
    },
    "trigger_type": {
      "type": "string",
      "enum": [
        "scheduled",
        "manual"
      ]
    }
  },
  "required": [
    "initiated_by",
    "id",
    "tenant_id",
    "schedule_id",
    "schedule_version",
    "trigger_type",
    "occurred_at",
    "status",
    "misfire"
  ],
  "type": "object"
}
```

## ResolutionCommand

```json
{
  "additionalProperties": false,
  "properties": {
    "action": {
      "type": "string",
      "enum": [
        "confirm_result",
        "terminate",
        "authorize_retry"
      ]
    },
    "invocation_id": {
      "type": "string"
    },
    "reason": {
      "type": "string",
      "minLength": 1,
      "maxLength": 4096
    },
    "result": {
      "additionalProperties": false,
      "properties": {
        "artifact_refs": {
          "items": {
            "type": "string"
          },
          "type": "array"
        },
        "canceled": {
          "type": "boolean"
        },
        "data": {},
        "error": {
          "additionalProperties": false,
          "properties": {
            "code": {
              "type": "string"
            },
            "message": {
              "type": "string"
            },
            "retryable": {
              "type": "boolean"
            },
            "stage": {
              "type": "string"
            },
            "status": {
              "type": "integer"
            }
          },
          "required": [
            "code",
            "message",
            "status",
            "retryable"
          ],
          "type": "object"
        },
        "exit_code": {
          "type": "integer"
        },
        "sources": {
          "items": {
            "additionalProperties": false,
            "properties": {
              "document_id": {
                "type": "string"
              },
              "source_id": {
                "type": "string"
              },
              "title": {
                "type": "string"
              },
              "url": {
                "type": "string"
              }
            },
            "required": [
              "url"
            ],
            "type": "object"
          },
          "type": "array"
        },
        "stderr": {
          "type": "string"
        },
        "stdout": {
          "type": "string"
        },
        "timed_out": {
          "type": "boolean"
        },
        "total_bytes": {
          "type": "integer"
        },
        "truncated": {
          "type": "boolean"
        }
      },
      "required": [
        "stdout",
        "stderr",
        "exit_code",
        "timed_out",
        "canceled",
        "truncated",
        "total_bytes"
      ],
      "type": "object"
    }
  },
  "required": [
    "action",
    "invocation_id",
    "reason"
  ],
  "type": "object",
  "description": "Reconcile the earliest uncertain invocation. Confirm supplies a bounded observed result. Terminate preserves unknown external outcomes. Authorize retry grants one fresh execution attempt under the same model tool-call identity; it can duplicate an external effect and does not reset budgets.",
  "allOf": [
    {
      "if": {
        "properties": {
          "action": {
            "const": "confirm_result"
          }
        }
      },
      "then": {
        "required": [
          "result"
        ]
      }
    }
  ]
}
```

## Resolution

```json
{
  "additionalProperties": false,
  "properties": {
    "action": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "execution_attempt_id": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "initiated_by": {
      "additionalProperties": false,
      "properties": {
        "subject_id": {
          "type": "string"
        },
        "subject_type": {
          "type": "string"
        },
        "tenant_id": {
          "type": "string"
        },
        "user_id": {
          "type": "string"
        }
      },
      "required": [
        "tenant_id",
        "subject_type",
        "subject_id"
      ],
      "type": "object"
    },
    "invocation_id": {
      "type": "string"
    },
    "new_execution_attempt_id": {
      "type": "string"
    },
    "operation_id": {
      "type": "string"
    },
    "reason": {
      "type": "string"
    },
    "result": {
      "additionalProperties": false,
      "properties": {
        "artifact_refs": {
          "items": {
            "type": "string"
          },
          "type": "array"
        },
        "canceled": {
          "type": "boolean"
        },
        "error_code": {
          "type": "string"
        },
        "exit_code": {
          "type": "integer"
        },
        "timed_out": {
          "type": "boolean"
        },
        "total_bytes": {
          "type": "integer"
        },
        "truncated": {
          "type": "boolean"
        }
      },
      "required": [
        "exit_code",
        "canceled",
        "timed_out",
        "truncated",
        "total_bytes",
        "artifact_refs"
      ],
      "type": "object"
    },
    "run_id": {
      "type": "string"
    },
    "run_status": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "run_id",
    "invocation_id",
    "execution_attempt_id",
    "action",
    "reason",
    "initiated_by",
    "operation_id",
    "run_status",
    "created_at"
  ],
  "type": "object"
}
```

## CheckCommand

```json
{
  "additionalProperties": false,
  "properties": {
    "probe": {
      "type": "string",
      "enum": [
        "tool_call"
      ]
    },
    "query": {
      "type": "string",
      "maxLength": 8192
    }
  },
  "type": "object"
}
```

## RuntimeLimits

```json
{
  "additionalProperties": false,
  "properties": {
    "max_active_checks": {
      "type": "integer"
    },
    "max_active_runs": {
      "type": "integer"
    },
    "max_check_jobs": {
      "type": "integer"
    },
    "max_environment_cpu_millis": {
      "type": "integer"
    },
    "max_environment_memory_mib": {
      "type": "integer"
    },
    "max_environment_pids": {
      "type": "integer"
    },
    "max_environment_seconds": {
      "type": "integer"
    },
    "max_queued_runs": {
      "type": "integer"
    },
    "max_ready_files": {
      "type": "integer"
    },
    "max_schedules": {
      "type": "integer"
    },
    "min_interval_seconds": {
      "type": "integer"
    }
  },
  "type": "object"
}
```

## ToolDefinition

```json
{
  "additionalProperties": false,
  "properties": {
    "description": {
      "type": "string"
    },
    "name": {
      "type": "string"
    },
    "parameters": {},
    "route": {
      "additionalProperties": false,
      "properties": {
        "adapter": {
          "type": "string"
        },
        "kind": {
          "type": "string"
        },
        "name": {
          "type": "string"
        },
        "server_id": {
          "type": "string"
        },
        "version": {
          "type": "string"
        }
      },
      "required": [
        "adapter",
        "server_id",
        "name",
        "kind",
        "version"
      ],
      "type": "object"
    }
  },
  "required": [
    "name",
    "description",
    "parameters"
  ],
  "type": "object"
}
```

## AssistantDelta

```json
{
  "type": "object",
  "description": "Best-effort transient text, without a durable SSE id. Deduplicate by message_id + attempt_id + delta_index. A new attempt replaces previous attempt text; gaps require final committed message/snapshot reconciliation.",
  "properties": {
    "type": {
      "type": "string",
      "const": "assistant.delta"
    },
    "conversation_id": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "attempt_id": {
      "type": "string"
    },
    "message_id": {
      "type": "string"
    },
    "delta_index": {
      "type": "integer",
      "minimum": 0
    },
    "text": {
      "type": "string"
    }
  },
  "required": [
    "type",
    "conversation_id",
    "run_id",
    "attempt_id",
    "message_id",
    "delta_index"
  ],
  "additionalProperties": false
}
```

## StreamReady

```json
{
  "type": "object",
  "description": "Connection opened; after_event_id echoes the starting durable replay boundary. This control does not advance a consumer checkpoint.",
  "properties": {
    "conversation_id": {
      "type": "string"
    },
    "after_event_id": {
      "type": "string"
    }
  },
  "required": [
    "conversation_id",
    "after_event_id"
  ],
  "additionalProperties": false
}
```

## StreamError

```json
{
  "type": "object",
  "description": "Connection-level recovery signal after SSE headers were sent. It does not mean the Run failed; reconnect with the last durable cursor.",
  "properties": {
    "code": {
      "type": "string",
      "const": "RECONNECT_REQUIRED"
    }
  },
  "required": [
    "code"
  ],
  "additionalProperties": false
}
```

## ModelRef

```json
{
  "type": "object",
  "properties": {
    "scope": {
      "enum": [
        "platform",
        "project"
      ]
    },
    "id": {
      "type": "string",
      "minLength": 1
    }
  },
  "required": [
    "scope",
    "id"
  ],
  "additionalProperties": false
}
```

## CredentialRef

```json
{
  "type": "object",
  "properties": {
    "scope": {
      "enum": [
        "platform",
        "project"
      ]
    },
    "id": {
      "type": "string",
      "minLength": 1
    }
  },
  "required": [
    "scope",
    "id"
  ],
  "additionalProperties": false
}
```

## ResourceAccess

```json
{
  "type": "object",
  "properties": {
    "mode": {
      "enum": [
        "user",
        "application",
        "channel",
        "schedule",
        "admin"
      ]
    },
    "owner": {
      "type": "string"
    },
    "source": {
      "type": "string"
    },
    "purpose": {
      "enum": [
        "business",
        "debug"
      ]
    }
  },
  "required": [
    "mode",
    "owner",
    "purpose"
  ],
  "additionalProperties": false
}
```

## AccessKeyCreate

```json
{
  "type": "object",
  "properties": {
    "subject_id": {
      "type": "string"
    },
    "purpose": {
      "enum": [
        "app_runtime"
      ]
    },
    "allowed_agent_ids": {
      "type": [
        "array",
        "null"
      ],
      "items": {
        "type": "string"
      }
    },
    "expires_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "additionalProperties": false,
  "required": [
    "subject_id"
  ]
}
```

## AccessKeyRotation

```json
{
  "type": "object",
  "properties": {
    "expires_at": {
      "type": "string",
      "format": "date-time"
    },
    "grace_seconds": {
      "type": "integer",
      "minimum": 0,
      "maximum": 86400
    }
  },
  "additionalProperties": false
}
```

## SecretUpdate

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "type": "string",
      "enum": [
        "model",
        "cli",
        "mcp",
        "retrieval",
        "channel",
        "webhook"
      ]
    },
    "value": {
      "type": "string",
      "minLength": 1,
      "maxLength": 65536,
      "writeOnly": true
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    }
  },
  "additionalProperties": false
}
```

## PlatformSecretWrite

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "const": "model"
    },
    "value": {
      "type": "string",
      "minLength": 1,
      "maxLength": 65536,
      "writeOnly": true
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    }
  },
  "required": [
    "purpose",
    "value"
  ],
  "additionalProperties": false
}
```

## PlatformSecretUpdate

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "const": "model"
    },
    "value": {
      "type": "string",
      "minLength": 1,
      "maxLength": 65536,
      "writeOnly": true
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    }
  },
  "additionalProperties": false
}
```

## PlatformModelProfile

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "context_window": {
      "type": "integer"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "max_output_tokens": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "parameters": {
      "additionalProperties": {},
      "type": "object"
    },
    "protocol": {
      "type": "string"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "credential_ref": {
      "$ref": "#/components/schemas/CredentialRef"
    },
    "disabled": {
      "type": "boolean"
    },
    "description": {
      "type": "string"
    },
    "scope": {
      "const": "platform"
    }
  },
  "required": [
    "id",
    "revision_id",
    "version",
    "retired",
    "scope"
  ],
  "type": "object"
}
```

## PlatformSecret

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "purpose": {
      "type": "string",
      "enum": [
        "model",
        "cli",
        "mcp",
        "retrieval",
        "channel",
        "webhook"
      ]
    },
    "description": {
      "type": "string"
    },
    "disabled": {
      "type": "boolean"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "mask": {
      "type": "string"
    },
    "scope": {
      "const": "platform"
    }
  },
  "additionalProperties": false,
  "required": [
    "scope"
  ]
}
```

## PlatformModelProfileWrite

```json
{
  "additionalProperties": false,
  "properties": {
    "context_window": {
      "type": "integer"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "max_output_tokens": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "parameters": {
      "additionalProperties": {},
      "type": "object"
    },
    "protocol": {
      "type": "string"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "credential_ref": {
      "type": "object",
      "properties": {
        "scope": {
          "const": "platform"
        },
        "id": {
          "type": "string"
        }
      },
      "required": [
        "scope",
        "id"
      ],
      "additionalProperties": false
    },
    "disabled": {
      "type": "boolean"
    },
    "description": {
      "type": "string"
    }
  },
  "required": [
    "endpoint",
    "model_id",
    "credential_ref"
  ],
  "type": "object"
}
```

## AvailableModel

```json
{
  "additionalProperties": false,
  "properties": {
    "api_key_env": {
      "type": "string"
    },
    "context_window": {
      "type": "integer"
    },
    "endpoint": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "max_output_tokens": {
      "type": "integer"
    },
    "model_id": {
      "type": "string"
    },
    "parameters": {
      "additionalProperties": {},
      "type": "object"
    },
    "protocol": {
      "type": "string"
    },
    "timeout_seconds": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    },
    "revision_id": {
      "type": "string"
    },
    "version": {
      "type": "integer"
    },
    "retired": {
      "type": "boolean"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "credential_ref": {
      "$ref": "#/components/schemas/CredentialRef"
    },
    "disabled": {
      "type": "boolean"
    },
    "description": {
      "type": "string"
    },
    "scope": {
      "enum": [
        "project",
        "platform"
      ]
    }
  },
  "required": [
    "id",
    "scope",
    "version",
    "revision_id"
  ],
  "type": "object"
}
```

## AdminInfo

```json
{
  "type": "object",
  "properties": {
    "api_version": {
      "type": "string"
    },
    "domain": {
      "const": "admin"
    },
    "features": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "enabled_execution_drivers": {
      "type": "array",
      "items": {
        "type": "string"
      }
    }
  },
  "required": [
    "api_version",
    "domain",
    "features",
    "enabled_execution_drivers"
  ],
  "additionalProperties": false
}
```

## CreateDebugConversation

```json
{
  "type": "object",
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "title": {
      "type": "string",
      "maxLength": 512
    },
    "metadata": {
      "type": "object"
    }
  },
  "required": [
    "agent_id"
  ],
  "additionalProperties": false
}
```

## CreateDebugRun

```json
{
  "type": "object",
  "properties": {
    "source_request_id": {
      "type": "string",
      "minLength": 1,
      "maxLength": 256
    },
    "input": {
      "$ref": "#/components/schemas/Input"
    },
    "metadata": {
      "type": "object"
    }
  },
  "required": [
    "source_request_id",
    "input"
  ],
  "additionalProperties": false
}
```

## AdminConversationView

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "agent_id": {
      "type": "string"
    },
    "external_context_key": {
      "type": "string"
    },
    "title": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "seq": {
      "type": "string"
    },
    "created_at": {
      "type": "string"
    },
    "updated_at": {
      "type": "string"
    },
    "blocked": {
      "type": "boolean"
    },
    "created_by": {
      "$ref": "#/components/schemas/Principal"
    },
    "metadata": {
      "type": "object"
    },
    "access": {
      "$ref": "#/components/schemas/ResourceAccess"
    },
    "purpose": {
      "enum": [
        "debug",
        "business"
      ]
    }
  },
  "required": [
    "id",
    "tenant_id",
    "binding_id",
    "agent_id",
    "status",
    "seq",
    "created_by",
    "created_at",
    "updated_at",
    "blocked"
  ],
  "additionalProperties": false
}
```

## AdminRunView

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "artifact_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "attempt_count": {
      "type": "integer"
    },
    "attention_since": {
      "format": "date-time",
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "cancel_requested": {
      "type": "boolean"
    },
    "compaction_count": {
      "type": "integer"
    },
    "config_revision": {
      "type": "string"
    },
    "context_overflow_recoveries": {
      "type": "integer"
    },
    "conversation_id": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "error": {
      "additionalProperties": false,
      "properties": {
        "code": {
          "type": "string"
        },
        "message": {
          "type": "string"
        },
        "retryable": {
          "type": "boolean"
        },
        "stage": {
          "type": "string"
        },
        "status": {
          "type": "integer"
        }
      },
      "required": [
        "code",
        "message",
        "status",
        "retryable"
      ],
      "type": "object"
    },
    "final_message_ids": {
      "items": {
        "type": "string"
      },
      "type": "array"
    },
    "finished_at": {
      "format": "date-time",
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "initiated_by": {
      "additionalProperties": false,
      "properties": {
        "subject_id": {
          "type": "string"
        },
        "subject_type": {
          "type": "string"
        },
        "tenant_id": {
          "type": "string"
        },
        "user_id": {
          "type": "string"
        }
      },
      "required": [
        "tenant_id",
        "subject_type",
        "subject_id"
      ],
      "type": "object"
    },
    "input": {
      "additionalProperties": false,
      "properties": {
        "content": {
          "items": {
            "additionalProperties": false,
            "properties": {
              "file_id": {
                "type": "string"
              },
              "text": {
                "type": "string"
              },
              "type": {
                "type": "string"
              }
            },
            "required": [
              "type"
            ],
            "type": "object"
          },
          "type": "array"
        }
      },
      "required": [
        "content"
      ],
      "type": "object"
    },
    "metadata": {
      "additionalProperties": {},
      "type": "object"
    },
    "model_step_count": {
      "type": "integer"
    },
    "paused_milliseconds": {
      "type": "integer"
    },
    "source_request_id": {
      "type": "string"
    },
    "started_at": {
      "format": "date-time",
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "step_attempt_count": {
      "type": "integer"
    },
    "summary_attempt_count": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    },
    "trigger_type": {
      "type": "string"
    },
    "usage": {
      "additionalProperties": false,
      "properties": {
        "input_tokens": {
          "type": "integer"
        },
        "output_tokens": {
          "type": "integer"
        },
        "total_tokens": {
          "type": "integer"
        }
      },
      "required": [
        "input_tokens",
        "output_tokens",
        "total_tokens"
      ],
      "type": "object"
    }
  },
  "required": [
    "compaction_count",
    "summary_attempt_count",
    "context_overflow_recoveries",
    "id",
    "tenant_id",
    "conversation_id",
    "binding_id",
    "agent_id",
    "status",
    "trigger_type",
    "source_request_id",
    "config_revision",
    "initiated_by",
    "input",
    "created_at",
    "model_step_count",
    "step_attempt_count",
    "attempt_count",
    "cancel_requested",
    "final_message_ids",
    "artifact_ids",
    "usage"
  ],
  "type": "object"
}
```

## AdminArtifactView

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "conversation_id": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "execution_attempt_id": {
      "type": "string"
    },
    "filename": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "invocation_id": {
      "type": "string"
    },
    "kind": {
      "type": "string"
    },
    "media_type": {
      "type": "string"
    },
    "run_id": {
      "type": "string"
    },
    "sha256": {
      "type": "string"
    },
    "size": {
      "type": "integer"
    },
    "tenant_id": {
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "conversation_id",
    "run_id",
    "invocation_id",
    "agent_id",
    "binding_id",
    "filename",
    "media_type",
    "size",
    "sha256",
    "kind",
    "created_at"
  ],
  "type": "object"
}
```

## AdminInputFileView

```json
{
  "additionalProperties": false,
  "properties": {
    "agent_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "created_at": {
      "format": "date-time",
      "type": "string"
    },
    "expires_at": {
      "format": "date-time",
      "type": "string"
    },
    "filename": {
      "type": "string"
    },
    "id": {
      "type": "string"
    },
    "media_type": {
      "type": "string"
    },
    "sha256": {
      "type": "string"
    },
    "size": {
      "type": "integer"
    },
    "state": {
      "type": "string",
      "enum": [
        "uploading",
        "ready",
        "deleted"
      ]
    },
    "tenant_id": {
      "type": "string"
    },
    "uploaded_by": {
      "additionalProperties": false,
      "properties": {
        "subject_id": {
          "type": "string"
        },
        "subject_type": {
          "type": "string"
        },
        "tenant_id": {
          "type": "string"
        },
        "user_id": {
          "type": "string"
        }
      },
      "required": [
        "tenant_id",
        "subject_type",
        "subject_id"
      ],
      "type": "object"
    },
    "access": {
      "$ref": "#/components/schemas/ResourceAccess"
    },
    "conversation_id": {
      "type": "string"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "filename",
    "media_type",
    "size",
    "sha256",
    "state",
    "uploaded_by",
    "created_at"
  ],
  "type": "object"
}
```
