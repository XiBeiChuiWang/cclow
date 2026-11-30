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
          },
          "cli_root": {
            "type": [
              "string",
              "null"
            ],
            "description": "软件根目录的绝对路径。local 缺省继承部署设置或 data_root/tools；Docker 为镜像内路径。bin 内入口只允许指向根目录内部。"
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
          },
          "provides": {
            "type": [
              "array",
              "null"
            ],
            "maxItems": 32,
            "items": {
              "type": "string"
            },
            "description": "提供的 CLI 逻辑名；缺省使用 binding ID。"
          },
          "version_args": {
            "type": [
              "array",
              "null"
            ],
            "maxItems": 8,
            "items": {
              "type": "string"
            },
            "description": "版本检查追加参数；缺省 --version，不携带账号。"
          },
          "version_constraint": {
            "type": [
              "string",
              "null"
            ],
            "maxLength": 128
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
          },
          "cli_requirements": {
            "type": [
              "array",
              "null"
            ],
            "maxItems": 32,
            "items": {
              "$ref": "#/components/schemas/CLIRequirement"
            }
          },
          "platform_ref": {
            "$ref": "#/components/schemas/PlatformSkillRef"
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

Requires administrator identity. Configuration writes validate dependency and secret ownership; resource revisions are immutable. 部署启用 local 时，新建项目同时生成 ID 为 default 的本地执行环境。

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

Durable IDs are conversation_id:seq (seq serialized as decimal string). Transient deltas and stream.ready/error controls have no ID. Resume only from the last durable ID; reconcile snapshot after reconnect. Slow clients reconnect; disconnect does not cancel the run. Transient progress is best effort and can precede replayed facts. Reverse proxies must disable buffering. Send Authorization: Bearer in headers; browser clients should use fetch streaming when custom authorization headers are needed. Cursor is exclusive; query/header cursors must agree. Invalid or unauthorized requests return problem JSON before opening the stream. Heartbeats are comments approximately every 10 seconds. The stream remains open after a run finishes because it belongs to the conversation. Ignore unknown event types; transient frames must not inherit a durable ID from the previous frame. See docs/http-sse-integration.md. 管理调试任务支持无 ID 的 reasoning_summary.delta。data 为与回答增量同结构的信封，按 attempt_id 和 delta_index 合并。已完成摘要可通过模型调用详情读取。 调试工作台收到持久事件 tool.invocation_started 或 tool.invocation_finished 后，可重新读取该任务的工具调用列表获取最新执行详情。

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

## GET /admin/v1/tenants/{tenant_id}/management-jobs

列出项目持久管理任务

鉴权：管理员。

按 created_at、id 倒序进行项目隔离的游标分页。limit 默认 20、范围 1–100，status 可筛选；原样回传 next_cursor，改变过滤条件时重新开始。任务输入和租约信息始终隐藏。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string", "enum": ["queued", "running", "canceling", "canceled", "succeeded", "failed", "needs_attention"]}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJobPage"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## GET /admin/v1/tenants/{tenant_id}/management-jobs/{job_id}

读取管理任务状态、结果和日志

鉴权：管理员。

只读取本项目任务。queued/running/canceling 为处理中；succeeded/failed/canceled/needs_attention 为结束状态。外部命令结果未知的 needs_attention 需要管理员核对，不能自动重放。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/management-jobs/{job_id}/cancellations

请求取消管理任务

鉴权：管理员。

登记取消意图；未开始任务可直接 canceled，执行中先 canceling。响应不保证业务外部副作用已撤销；重复命令以原 Key 查询结果。无请求体。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "轮询该项目 management-jobs/{id}；202 仅表示排队接收。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-installations

安装或更新项目 CLI 并发布绑定

鉴权：管理员。

运行 npm/pip/显式 argv 安装到项目/环境专有的新版本目录。local 使用清理后的环境；Docker 在所选镜像中执行、只写新安装目录，业务运行只读挂载。npm/pip 基础运行时须由所选环境提供。更新必须传当前 CLI binding expected_version；安装/可执行验证成功后才 CAS 切换，失败保留旧绑定。与授权账号无关。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIInstallationRequest"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "轮询该项目 management-jobs/{id}；202 仅表示排队接收。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "MANAGEMENT_QUEUE_FULL；全局或项目管理任务队列容量已满，retryable=true，稍后用同一幂等键重试。",
    "headers": {
      "Retry-After": {
        "description": "当前建议 1 秒后重试。",
        "schema": {
          "type": "string",
          "const": "1"
        }
      }
    },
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

## POST /admin/v1/tenants/{tenant_id}/skill-imports

上传 Skill 或从 GitHub 创建候选导入任务

鉴权：管理员。

JSON 仅允许 github.com 仓库，ref 先解析为实际 commit，再下载有界 ZIP。私有仓库 credential_ref 为本项目 cli-purpose 密钥引用，不接受原始 Token。multipart 必须恰好一个 file：ZIP 最多 20 MiB 或单个 SKILL.md 最多 1 MiB。GitHub 下载最多 64 MiB，解压总读取最多 128 MiB；每个 Skill 最多 256 文件/8 MiB、每文件 1 MiB。拒绝绝对/穿越路径、软硬链接、设备文件与重复条目。仅暂存和验证，不执行代码；多个候选需逐项应用。 完整公开结果（含所有候选与文件校验映射）序列化 UTF-8 JSON 最多 8 MiB；超限在任务中明确 failed/MANAGEMENT_RESULT_TOO_LARGE，不截断候选，可缩小子目录或分批导入。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SkillImportRequest"
      }
    },
    "multipart/form-data": {
      "schema": {
        "$ref": "#/components/schemas/SkillImportUpload"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "轮询该项目 management-jobs/{id}；202 仅表示排队接收。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "请求或文件超过允许大小。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "Content-Type 不支持。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "MANAGEMENT_QUEUE_FULL；全局或项目管理任务队列容量已满，retryable=true，稍后用同一幂等键重试。",
    "headers": {
      "Retry-After": {
        "description": "当前建议 1 秒后重试。",
        "schema": {
          "type": "string",
          "const": "1"
        }
      }
    },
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

## POST /admin/v1/tenants/{tenant_id}/skill-imports/{job_id}/skills

发布一个已验证的 Skill 候选

鉴权：管理员。

仅成功的本项目 Skill 导入任务可用。path 必须匹配 candidates，不能传服务器路径。创建省略 expected_version，返回 201；更新必须携带当前 version，返回 200，并保留资源 alias/override。内容先验证并发布不可变包，CAS 成功才切换配置，已有 Run 保留原快照。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SkillImportApplyRequest"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "本项目 Skill 资源详情地址。"
      },
      "ETag": {
        "schema": {
          "type": "string"
        },
        "description": "资源版本强标签，例如 \"v3\"。"
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "当前资源版本已变化；读取新版本后明确重试。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "Content-Type 不支持。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "200": {
    "description": "更新已有资源成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "本项目 Skill 资源详情地址。"
      },
      "ETag": {
        "schema": {
          "type": "string"
        },
        "description": "资源版本强标签，例如 \"v3\"。"
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  }
}
```

## POST /admin/v1/tenants/{tenant_id}/skills/{resource_id}/restorations

以当前 CAS 恢复历史 Skill 包

鉴权：管理员。

revision_id 必须属于同项目同 Skill ID 且引用已导入的不可变包。expected_version 是当前资源版本，必填且大于零；不使用 If-Match。恢复通过新配置修订发布历史内容，不覆盖历史，内容漂移时拒绝。历史可通过 /revisions?resource_kind=skills&resource_id=... 查询。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SkillRestorationRequest"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Skill"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "本项目 Skill 资源详情地址。"
      },
      "ETag": {
        "schema": {
          "type": "string"
        },
        "description": "资源版本强标签，例如 \"v3\"。"
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "当前资源版本已变化；读取新版本后明确重试。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "Content-Type 不支持。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## GET /admin/v1/tenants/{tenant_id}/cli-auth-providers

列出项目 CLI 授权方式

鉴权：管理员。

管理员读取本项目 Provider 元数据；当前一次返回按 ID 排序的全部可见记录、has_more=false，无 limit/cursor。Provider 配置不包含账号秘密。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIAuthProviderPage"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-auth-providers

创建项目 CLI 授权方式

鉴权：管理员。

static_env 注入加密静态变量；cli_profile 配置隔离 Profile 的登录/状态/退出 argv；feishu_oauth 复用指定飞书 Binding；unsupported 明确标记无法支持的登录方式。Idempotency-Key 相同输入原子重放公开元数据，变更输入 409；当前不输出 Idempotency-Replayed 标记，也无单资源 GET/Location。Provider 无通用 PATCH/DELETE 接口。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIAuthProviderWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIAuthProvider"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## GET /admin/v1/tenants/{tenant_id}/cli-connections

列出项目 CLI 授权账号

鉴权：管理员。

只返回本项目公开元数据，可包含项目账号及明确用户账号。当前一次返回按 ID 排序的全部可见记录、has_more=false，无 limit/cursor；不返回静态 env、Token 或 Profile。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIConnectionPage"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-connections

创建项目或指定用户的授权账号

鉴权：管理员。

mode=project 不得带 user_id；mode=user 必须明确 user_id。static_env 必须带写入专用 env，其他方式不接受 env。秘密用部署主密钥加密；元数据幂等重放无 Idempotency-Replayed 标记，变更输入 409。没有单账号 GET/Location；用列表发现 ID。安装不等于登录成功。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIConnectionCreate"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIConnection"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/revocations

撤销项目内授权账号

鉴权：管理员。

立即阻止后续工具调用并使旧授权会话失效，秘密不返回。无请求体；幂等重放公开元数据但当前无 Idempotency-Replayed 标记。若要重新授权，显式创建新会话；不能靠业务请求悄悄恢复撤销状态。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `connection_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIConnection"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/jobs

执行账号登录、状态检查或退出

鉴权：管理员。

action=login/status/logout，对 cli_profile 在所选环境与独立持久 Profile 中运行 argv；不修改全局 HOME。非 profile 登录需走静态凭证或 OAuth 会话，返回明确不支持。返回管理任务并轮询；登录日志可能显示 URL/验证码，status/logout 输出抑制。幂等复用任务，但当前不提供 Idempotency-Replayed 标记。 实时浏览器/设备提示仅接收适配器 stdout 的 CCLOW_AUTH_INSTRUCTION JSON 行（HTTPS url 与可选 code，或 prompt=enter_code）；普通 stdout/stderr 最多缓冲 16 KiB，仅成功退出后按最终 Profile 凭证脱敏再输出；失败/中断/发送输入后普通输出不记录。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `connection_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIAuthJobRequest"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "轮询该项目 management-jobs/{id}；202 仅表示排队接收。",
        "schema": {
          "type": "string"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "MANAGEMENT_QUEUE_FULL；全局或项目管理任务队列容量已满，retryable=true，稍后用同一幂等键重试。",
    "headers": {
      "Retry-After": {
        "description": "当前建议 1 秒后重试。",
        "schema": {
          "type": "string",
          "const": "1"
        }
      }
    },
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

## POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/inputs

向正在登录的 CLI 发送一次临时输入

鉴权：管理员。

仅发送到当前服务主机上活跃 login 的 stdin，服务追加换行；1–8192 字节，禁止 NUL。输入不入日志/数据库，不要求 Idempotency-Key，不保存、不重放。发送后抑制后续 CLI 输出以防回显秘密。没有活动输入或在其他主机时 409 CLI_INPUT_UNAVAILABLE；TTY/桌面专用流程不会伪装成功。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `connection_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CLIAuthInput"
      }
    }
  }
}
```

返回定义：

```json
{
  "204": {
    "description": "成功"
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/tenants/{tenant_id}/cli-auth-sessions

为账号生成新的飞书浏览器授权入口

鉴权：管理员。

仅 feishu_oauth；返回十分钟一次性 connect_url，绑定项目、账号代次和发起人。每次调用创建新能力，故意不要求幂等键、不缓存/重放响应；不要记录链接。最多每项目 1000 个未结束会话。个人账号必须是可信 Feishu 发送人身份；明确为已撤销账号建会话会更新为 pending，旧会话不会恢复。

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
        "$ref": "#/components/schemas/CLIAuthSessionCreate"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIAuthSession"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## GET /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}/connection

查看飞书长连接/回调接收状态

鉴权：管理员。

仅本项目有效飞书 Binding；返回脱敏传输状态，webhook 模式固定表明 webhook。websocket 配置变更/停用/秘密轮换在后台轮询后应用，连接/重连由官方 SDK 执行；每 App 只允许一个接收 Binding，租约避免重复实例消费。connected 不等于消息订阅、业务权限或 Delivery 回复均已成功；继续结合检查任务、会话事件和投递记录诊断。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `resource_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/FeishuConnectionStatus"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## GET /admin/v1/tenants/{tenant_id}/environments/{resource_id}/cli-tools

读取当前节点 CLI 软件检查缓存

鉴权：管理员。

只读缓存，不执行命令、不读取 CLI 登录态。启动后与每 60 秒后台检查；手动检查使用 cli-checks。环境变更后缓存为 unchecked。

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
          "$ref": "#/components/schemas/CLIInventory"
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

## POST /admin/v1/tenants/{tenant_id}/environments/{resource_id}/cli-checks

提交 CLI 软件检查任务

鉴权：管理员。

管理员触发有界版本检查，202 后轮询 management-jobs。干净 HOME，不加载账号或密钥；显式 binding 可定制 version_args，缺省 --version。只读所选环境的软件；不会安装。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string"}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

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
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "轮询该项目 management-jobs/{id}；202 仅表示排队接收。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "MANAGEMENT_QUEUE_FULL；全局或项目管理任务队列容量已满，retryable=true，稍后用同一幂等键重试。",
    "headers": {
      "Retry-After": {
        "description": "当前建议 1 秒后重试。",
        "schema": {
          "type": "string",
          "const": "1"
        }
      }
    },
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

## GET /admin/v1/tenants/{tenant_id}/skills/{resource_id}/dependencies

检查 Skill 的 CLI 依赖

鉴权：管理员。

合并 cclow.yaml 与项目补充的 cli_requirements；可选择 environment_id 对照缓存。不执行命令。不提供环境时为 environment_required。Agent 显式选择 CLI binding 的优先级不参与此环境级预览，实际任务使用 Agent 配置解析。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `tenant_id` | path | 是 | `{"type": "string"}` |
| `resource_id` | path | 是 | `{"type": "string"}` |
| `environment_id` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/SkillDependencies"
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

## GET /admin/v1/management-jobs/{job_id}

获取平台管理任务

鉴权：管理员。

根据任务 ID 读取平台任务状态和日志。平台任务的 tenant_id 为空。查看项目任务时使用对应的项目接口。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    }
  },
  "400": {
    "description": "请求或候选输入无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要平台管理权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "平台任务或候选不存在。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/management-jobs/{job_id}/cancellations

取消平台管理任务

鉴权：管理员。

登记平台任务的取消意图。未开始任务可直接 canceled，执行中先 canceling。无请求体。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "平台任务地址 /admin/v1/management-jobs/{job_id}。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "请求或候选输入无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要平台管理权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "平台任务或候选不存在。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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

## POST /admin/v1/skill-imports

上传包或从公开 GitHub 仓库创建公共 Skill 导入任务

鉴权：管理员。

暂存文件和验证 Skill 供管理员选择。支持单个 ZIP 文件（最多 20 MiB）、SKILL.md（最多 1 MiB）或公开 GitHub 仓库。GitHub ref 解析为实际 commit，再下载最多 64 MiB 的归档。解包验证沿用项目 Skill 的规则。任务完整结果最多 8 MiB，超限返回 MANAGEMENT_RESULT_TOO_LARGE，可缩小仓库子目录或分批导入。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/PublicSkillImportRequest"
      }
    },
    "multipart/form-data": {
      "schema": {
        "$ref": "#/components/schemas/SkillImportUpload"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "description": "平台任务地址 /admin/v1/management-jobs/{job_id}。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "请求或候选输入无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要平台管理权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "平台任务或候选不存在。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "请求或文件超过允许大小。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "Content-Type 不支持。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "429": {
    "description": "MANAGEMENT_QUEUE_FULL；管理任务队列容量已满，稍后用同一幂等键重试。",
    "headers": {
      "Retry-After": {
        "description": "当前建议 1 秒后重试。",
        "schema": {
          "type": "string",
          "const": "1"
        }
      }
    },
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

## POST /admin/v1/skill-imports/{job_id}/skills

发布已验证的候选到公共 Skill 库

鉴权：管理员。

使用成功的平台导入任务及其候选 path。创建时省略 expected_version 或传 0，返回 201。更新时携带当前资源版本，成功返回 200 和新修订。项目中的现有引用继续使用原来选择的修订。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `job_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[A-Za-z0-9_.:-]+$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SkillImportApplyRequest"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSkill"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "公共 Skill 详情地址 /admin/v1/skills/{resource_id}。"
      },
      "ETag": {
        "schema": {
          "type": "string"
        },
        "description": "资源版本强标签，例如 \"v3\"。"
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  },
  "400": {
    "description": "请求或候选输入无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要平台管理权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "平台任务或候选不存在。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "当前资源版本已变化；读取新版本后明确重试。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "Content-Type 不支持。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "200": {
    "description": "更新已有资源成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSkill"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "公共 Skill 详情地址 /admin/v1/skills/{resource_id}。"
      },
      "ETag": {
        "schema": {
          "type": "string"
        },
        "description": "资源版本强标签，例如 \"v3\"。"
      },
      "Idempotency-Replayed": {
        "schema": {
          "type": "string",
          "const": "true"
        },
        "description": "仅同一命令重放时输出。"
      }
    }
  }
}
```

## GET /admin/v1/skill-groups

列出公共 Skill 组

鉴权：管理员。

按组 ID 分页列出当前公共 Skill 组及其固定成员。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "组列表。",
    "content": {
      "application/json": {
        "schema": {
          "type": "object",
          "additionalProperties": false,
          "properties": {
            "items": {
              "type": "array",
              "items": {
                "$ref": "#/components/schemas/PlatformSkillGroup"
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
    "description": "请求、组名或成员无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效、过期或缺失。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要管理员权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理端持久化不可用。",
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

## POST /admin/v1/skill-groups

创建公共 Skill 组

鉴权：管理员。

保存可批量添加到项目的公共 Skill 组。成员引用当前仍在公共库中启用的 Skill 的具体已发布修订。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,256}$"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/PlatformSkillGroupWrite"
      }
    }
  }
}
```

返回定义：

```json
{
  "201": {
    "description": "已创建。",
    "headers": {
      "Location": {
        "description": "公共 Skill 组详情地址。",
        "schema": {
          "type": "string"
        }
      },
      "ETag": {
        "description": "资源版本强标签，例如 \"v1\"。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "description": "同一命令重放时返回。",
        "schema": {
          "type": "string",
          "const": "true"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSkillGroup"
        }
      }
    }
  },
  "400": {
    "description": "请求、组名或成员无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效、过期或缺失。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要管理员权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "组 ID 已存在、幂等键冲突或引用的公共 Skill 已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "413": {
    "description": "请求体超出大小限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "请求媒体类型错误。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理端持久化不可用。",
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

## GET /admin/v1/skill-groups/{resource_id}

读取公共 Skill 组

鉴权：管理员。

返回组版本和成员固定的公共 Skill 修订。发布新 Skill 修订后，组仍引用原修订。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `resource_id` | path | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9_-]{1,96}$"}` |
| `If-None-Match` | header | 否 | `{"type": "string"}` |

返回定义：

```json
{
  "200": {
    "description": "组详情。",
    "headers": {
      "ETag": {
        "description": "资源版本强标签，例如 \"v1\"。",
        "schema": {
          "type": "string"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSkillGroup"
        }
      }
    }
  },
  "304": {
    "description": "组未修改。",
    "headers": {
      "ETag": {
        "description": "资源版本强标签，例如 \"v1\"。",
        "schema": {
          "type": "string"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效、过期或缺失。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要管理员权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "组不存在或已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理端持久化不可用。",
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

## PATCH /admin/v1/skill-groups/{resource_id}

更新公共 Skill 组

鉴权：管理员。

使用 JSON Merge Patch 更新组名或完整成员列表。更新时校验全部成员引用。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `resource_id` | path | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9_-]{1,96}$"}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,256}$"}` |
| `If-Match` | header | 是 | `{"type": "string"}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "$ref": "#/components/schemas/PlatformSkillGroupPatch"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "已更新。",
    "headers": {
      "ETag": {
        "description": "资源版本强标签，例如 \"v1\"。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "description": "同一命令重放时返回。",
        "schema": {
          "type": "string",
          "const": "true"
        }
      }
    },
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/PlatformSkillGroup"
        }
      }
    }
  },
  "400": {
    "description": "请求、组名或成员无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效、过期或缺失。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要管理员权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "组不存在或已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "组 ID 已存在、幂等键冲突或引用的公共 Skill 已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "资源版本不匹配。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "415": {
    "description": "请求媒体类型错误。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "必须提供 If-Match。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理端持久化不可用。",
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

## DELETE /admin/v1/skill-groups/{resource_id}

退役公共 Skill 组

鉴权：管理员。

从公共 Skill 组列表移除该组。项目已经添加的 Skill 继续使用所选修订。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `resource_id` | path | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9_-]{1,96}$"}` |
| `Idempotency-Key` | header | 是 | `{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,256}$"}` |
| `If-Match` | header | 是 | `{"type": "string"}` |

返回定义：

```json
{
  "204": {
    "description": "已退役。",
    "headers": {
      "ETag": {
        "description": "资源版本强标签，例如 \"v1\"。",
        "schema": {
          "type": "string"
        }
      },
      "Idempotency-Replayed": {
        "description": "同一命令重放时返回。",
        "schema": {
          "type": "string",
          "const": "true"
        }
      }
    }
  },
  "400": {
    "description": "请求、组名或成员无效。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效、过期或缺失。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "需要管理员权限。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "组不存在或已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "组 ID 已存在、幂等键冲突或引用的公共 Skill 已退役。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "412": {
    "description": "资源版本不匹配。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "428": {
    "description": "必须提供 If-Match。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理端持久化不可用。",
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

## GET /admin/v1/skills

读取平台公共 Skill

鉴权：管理员。

公共 Skill 可以直接导入，也可以从项目发布。项目引用具体修订。退役后停止接受新引用，现有引用继续使用所选修订。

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
                "$ref": "#/components/schemas/PlatformSkill"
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

## POST /admin/v1/skills

发布项目 Skill 到公共库

鉴权：管理员。

平台管理员可发布已有项目的 Skill。发布固定内容，项目引用具体修订。退役后不再提供给新选择，已引用修订可继续使用。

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
        "$ref": "#/components/schemas/PlatformSkillWrite"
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
          "$ref": "#/components/schemas/PlatformSkill"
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

## GET /admin/v1/skills/{resource_id}

读取平台公共 Skill

鉴权：管理员。

公共 Skill 可以直接导入，也可以从项目发布。项目引用具体修订。退役后停止接受新引用，现有引用继续使用所选修订。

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
          "$ref": "#/components/schemas/PlatformSkill"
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

## PATCH /admin/v1/skills/{resource_id}

发布公共 Skill 的新版本

鉴权：管理员。

平台管理员可发布已有项目的 Skill。发布固定内容，项目引用具体修订。退役后不再提供给新选择，已引用修订可继续使用。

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
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "id": {
            "type": "string",
            "pattern": "^[A-Za-z0-9_-]{1,96}$"
          },
          "source_project": {
            "type": "string",
            "pattern": "^[A-Za-z0-9_-]{1,96}$"
          },
          "source_skill": {
            "type": "string",
            "pattern": "^[A-Za-z0-9_-]{1,96}$"
          },
          "source_revision_id": {
            "type": "string",
            "pattern": "^[A-Za-z0-9_-]{1,96}$"
          }
        }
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

## DELETE /admin/v1/skills/{resource_id}

从公共库退役 Skill

鉴权：管理员。

平台管理员可发布已有项目的 Skill。发布固定内容，项目引用具体修订。退役后不再提供给新选择，已引用修订可继续使用。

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

## GET /admin/v1/cli-tools

读取平台公共软件清单

鉴权：管理员。

只读当前节点的公共本地软件检查缓存。

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/CLIInventory"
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

## POST /admin/v1/cli-tools/checks

检查平台公共软件

鉴权：管理员。

以临时 HOME 探测公共软件目录，更新当前节点缓存并返回清单。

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
          "$ref": "#/components/schemas/CLIInventory"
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

## POST /admin/v1/assistant/turns

在后台配置助手中提交一轮对话

鉴权：管理员。

按请求选择一个启用的公共模型。SSE 使用 assistant.ready、assistant.text、assistant.activity、assistant.done、assistant.error 事件。文本包含 id 和 text。活动包含 id、name、status、message，可带 job_id 和短期授权 url。同一活动 ID 更新原位置。断开后后台已经受理的管理任务按任务状态继续，重新打开后台可查具体资源或任务。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/AdminAssistantTurn"
      }
    }
  }
}
```

返回定义：

```json
{
  "200": {
    "description": "当前轮的配置助手 SSE 事件流",
    "content": {
      "text/event-stream": {
        "schema": {
          "type": "string"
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
  "415": {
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

## POST /admin/v1/cli-installations

安装公共 CLI

鉴权：管理员。

在启用 local 的执行节点安装到公共软件目录，成功后可在项目中选择相应版本。相同现有版本可复用。使用返回的任务 ID 读取进度、日志和实际版本。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/SharedCLIInstallation"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "已受理公共软件安装任务",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJob"
        }
      }
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "平台级管理任务详情路径。"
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
  "415": {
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

## GET /admin/v1/management-jobs

列出平台安装与导入任务

鉴权：管理员。

返回平台级的持久管理任务，可查询公共 CLI 安装和公共 Skill 导入的状态。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string", "enum": ["queued", "running", "canceling", "canceled", "succeeded", "failed", "needs_attention"]}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/ManagementJobPage"
        }
      }
    }
  },
  "400": {
    "description": "输入、身份归属、相对路径或一次性会话无效；读取 code 判断具体原因。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "401": {
    "description": "Bearer 凭证无效/过期。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "403": {
    "description": "身份用途或个人账号归属不允许；服务 Key 缺少可信 UserID 也会拒绝。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "404": {
    "description": "项目、资源或可见账号不存在；跨项目/跨用户对象不披露。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "409": {
    "description": "幂等输入冲突、版本冲突、任务未完成、输入不可用或队列/会话限制。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "503": {
    "description": "管理存储、主密钥、部署能力或所需凭证不可用。",
    "content": {
      "application/problem+json": {
        "schema": {
          "$ref": "#/components/schemas/Problem"
        }
      }
    }
  },
  "default": {
    "description": "其他失败，RFC 9457 Problem；不得解析错误文案作为状态机。",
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
      "type": "string",
      "description": "事实记录中的发起者类型，例如 admin/platform/application/schedule；管理接口鉴权只接受管理员。"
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
    },
    "installation_id": {
      "type": "string",
      "description": "管理安装任务生成的安装版本 ID；发布后绑定到该版本目录。"
    },
    "auth": {
      "$ref": "#/components/schemas/CLIAuthBinding"
    },
    "provides": {
      "type": "array",
      "maxItems": 32,
      "items": {
        "type": "string"
      },
      "description": "提供的 CLI 逻辑名；缺省使用 binding ID。"
    },
    "version_args": {
      "type": "array",
      "maxItems": 8,
      "items": {
        "type": "string"
      },
      "description": "版本检查追加参数；缺省 --version，不携带账号。"
    },
    "version_constraint": {
      "type": "string",
      "maxLength": 128,
      "description": "可选 SemVer 范围。选择公共软件时保存实际版本的精确约束。"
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
    },
    "installation_id": {
      "type": "string",
      "description": "管理安装任务生成的安装版本 ID；发布后绑定到该版本目录。"
    },
    "auth": {
      "$ref": "#/components/schemas/CLIAuthBinding"
    },
    "provides": {
      "type": "array",
      "maxItems": 32,
      "items": {
        "type": "string"
      },
      "description": "提供的 CLI 逻辑名；缺省使用 binding ID。"
    },
    "version_args": {
      "type": "array",
      "maxItems": 8,
      "items": {
        "type": "string"
      },
      "description": "版本检查追加参数；缺省 --version，不携带账号。"
    },
    "version_constraint": {
      "type": "string",
      "maxLength": 128,
      "description": "可选 SemVer 范围。选择公共软件时保存实际版本的精确约束。"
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
          "type": "string",
          "description": "飞书自建应用 AppID；同一 App 只能有一个长连接消息接收 Binding。"
        },
        "app_secret_env": {
          "type": "string",
          "description": "本项目 channel-purpose 秘密引用（例如 secret:feishu_app_secret）或受信任部署环境引用；不是应用 Secret 明文。"
        },
        "bot_open_id": {
          "type": "string"
        },
        "default_chat_id": {
          "type": "string"
        },
        "encrypt_key_env": {
          "type": "string",
          "description": "可选 webhook Encrypt Key 引用，项目秘密 purpose=channel；不是密钥明文。"
        },
        "group_policy": {
          "type": "string",
          "description": "mention 默认仅群 @ 机器人时响应；all 接收全部符合条件消息。",
          "enum": [
            "mention",
            "all",
            ""
          ],
          "default": "mention"
        },
        "tenant_key": {
          "type": "string"
        },
        "verification_token_env": {
          "type": "string",
          "description": "HTTP webhook 必填的 Verification Token 引用；websocket 不要求。项目秘密 purpose=channel。"
        },
        "mode": {
          "type": "string",
          "description": "websocket 为官方 SDK 长连接接收事件，无公网消息回调要求；省略/空保留 legacy webhook。两种模式共用私聊/群聊/话题及回复逻辑。",
          "enum": [
            "websocket",
            "webhook",
            ""
          ],
          "default": "webhook"
        }
      },
      "required": [
        "app_id",
        "app_secret_env"
      ],
      "type": "object",
      "allOf": [
        {
          "if": {
            "required": [
              "mode"
            ],
            "properties": {
              "mode": {
                "const": "websocket"
              }
            }
          },
          "then": {},
          "else": {
            "required": [
              "verification_token_env"
            ]
          }
        }
      ]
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
          "type": "string",
          "description": "飞书自建应用 AppID；同一 App 只能有一个长连接消息接收 Binding。"
        },
        "app_secret_env": {
          "type": "string",
          "description": "本项目 channel-purpose 秘密引用（例如 secret:feishu_app_secret）或受信任部署环境引用；不是应用 Secret 明文。"
        },
        "bot_open_id": {
          "type": "string"
        },
        "default_chat_id": {
          "type": "string"
        },
        "encrypt_key_env": {
          "type": "string",
          "description": "可选 webhook Encrypt Key 引用，项目秘密 purpose=channel；不是密钥明文。"
        },
        "group_policy": {
          "type": "string",
          "description": "mention 默认仅群 @ 机器人时响应；all 接收全部符合条件消息。",
          "enum": [
            "mention",
            "all",
            ""
          ],
          "default": "mention"
        },
        "tenant_key": {
          "type": "string"
        },
        "verification_token_env": {
          "type": "string",
          "description": "HTTP webhook 必填的 Verification Token 引用；websocket 不要求。项目秘密 purpose=channel。"
        },
        "mode": {
          "type": "string",
          "description": "websocket 为官方 SDK 长连接接收事件，无公网消息回调要求；省略/空保留 legacy webhook。两种模式共用私聊/群聊/话题及回复逻辑。",
          "enum": [
            "websocket",
            "webhook",
            ""
          ],
          "default": "webhook"
        }
      },
      "required": [
        "app_id",
        "app_secret_env"
      ],
      "type": "object",
      "allOf": [
        {
          "if": {
            "required": [
              "mode"
            ],
            "properties": {
              "mode": {
                "const": "websocket"
              }
            }
          },
          "then": {},
          "else": {
            "required": [
              "verification_token_env"
            ]
          }
        }
      ]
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
    },
    "cli_root": {
      "type": "string",
      "description": "软件根目录的绝对路径。local 缺省继承部署设置或 data_root/tools；Docker 为镜像内路径。bin 内入口只允许指向根目录内部。"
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
    },
    "cli_root": {
      "type": "string",
      "description": "软件根目录的绝对路径。local 缺省继承部署设置或 data_root/tools；Docker 为镜像内路径。bin 内入口只允许指向根目录内部。"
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
    },
    "provenance": {
      "$ref": "#/components/schemas/SkillProvenance"
    },
    "cli_requirements": {
      "type": "array",
      "maxItems": 32,
      "items": {
        "$ref": "#/components/schemas/CLIRequirement"
      }
    },
    "platform_ref": {
      "$ref": "#/components/schemas/PlatformSkillRef"
    }
  },
  "type": "object",
  "oneOf": [
    {
      "required": [
        "path"
      ]
    },
    {
      "required": [
        "platform_ref"
      ]
    }
  ],
  "description": "提供项目托管路径，或仅使用 platform_ref 引用固定的公共版本。"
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
    },
    "provenance": {
      "$ref": "#/components/schemas/SkillProvenance",
      "readOnly": true
    },
    "cli_requirements": {
      "type": "array",
      "maxItems": 32,
      "items": {
        "$ref": "#/components/schemas/CLIRequirement"
      }
    },
    "platform_ref": {
      "$ref": "#/components/schemas/PlatformSkillRef"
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
    "message_id": {
      "type": "string",
      "description": "该模型调用关联的消息 ID，可用于将推理摘要与已保存的助手消息关联。"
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
    },
    "reasoning_effort": {
      "type": "string"
    },
    "reasoning_summary": {
      "type": "string",
      "description": "调试任务中可展示的提供方推理摘要，最多 32 KiB。"
    },
    "reasoning_summary_status": {
      "type": "string",
      "enum": [
        "requested",
        "disabled",
        "unsupported"
      ],
      "description": "调试模型调用的摘要请求状态。requested 表示已配置请求摘要，实际返回内容见 reasoning_summary。"
    },
    "reasoning_tokens": {
      "type": "integer",
      "minimum": 0,
      "description": "提供方返回的调试推理 Token 数。"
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
    },
    "trace": {
      "type": "object",
      "additionalProperties": false,
      "description": "管理员调试任务的执行详情。命令预览最多 2048 字节，标准输出和错误输出各最多 4096 字节。",
      "properties": {
        "command": {
          "type": "string"
        },
        "path": {
          "type": "string"
        },
        "skill_name": {
          "type": "string"
        },
        "stdout": {
          "type": "string"
        },
        "stderr": {
          "type": "string"
        },
        "output_limited": {
          "type": "boolean"
        },
        "workspace_changes": {
          "type": "object",
          "additionalProperties": false,
          "description": "工作区文件工具的结果，或命令前后从文件元数据检测到的变化，最多 100 项。",
          "properties": {
            "limited": {
              "type": "boolean"
            },
            "files": {
              "type": "array",
              "items": {
                "type": "object",
                "additionalProperties": false,
                "properties": {
                  "path": {
                    "type": "string"
                  },
                  "change": {
                    "type": "string",
                    "enum": [
                      "created",
                      "modified",
                      "deleted",
                      "written"
                    ]
                  }
                },
                "required": [
                  "path",
                  "change"
                ]
              }
            }
          },
          "required": [
            "files"
          ]
        }
      }
    },
    "skill_name": {
      "type": "string",
      "description": "成功读取的 Skill 名称。"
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
    },
    "credential_context": {
      "type": "string",
      "enum": [
        "private",
        "group"
      ],
      "readOnly": true,
      "description": "可信渠道适配器设置的个人凭证上下文；飞书私聊为 private、群聊为 group。HTTP 请求体不能设置。未设置不表示请求方可选择个人账号。"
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

## CLIConnection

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
    "provider_id": {
      "type": "string"
    },
    "mode": {
      "type": "string",
      "enum": [
        "project",
        "user"
      ]
    },
    "user_id": {
      "type": "string",
      "description": "仅 user 模式输出所属可信最终用户；不来自提示词。"
    },
    "label": {
      "type": "string"
    },
    "status": {
      "type": "string",
      "enum": [
        "pending",
        "active",
        "revoked",
        "expired",
        "unsupported"
      ]
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "expires_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "tenant_id",
    "provider_id",
    "mode",
    "status",
    "created_at",
    "updated_at"
  ],
  "additionalProperties": false,
  "description": "公开账号元数据。绝不返回 env、Token、refresh_token、Profile 路径、密文或内部版本代号。撤销立即影响后续工具调用。"
}
```

## CLIConnectionCreate

```json
{
  "type": "object",
  "properties": {
    "provider_id": {
      "type": "string",
      "description": "授权提供方 ID，项目内唯一。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$"
    },
    "label": {
      "type": "string",
      "maxLength": 256
    },
    "env": {
      "type": "object",
      "writeOnly": true,
      "minProperties": 1,
      "maxProperties": 64,
      "propertyNames": {
        "pattern": "^[A-Z][A-Z0-9_]{0,95}$"
      },
      "additionalProperties": {
        "type": "string",
        "minLength": 1,
        "maxLength": 16384
      },
      "description": "仅 static_env 接受，且必填 1–64 个值。禁止 HOME/PATH/CCLOW_/LD_/DYLD_/XDG_/PYTHON 等保留名称；值加密保存，不回显。"
    },
    "mode": {
      "type": "string",
      "enum": [
        "project",
        "user"
      ]
    },
    "user_id": {
      "type": "string",
      "description": "mode=user 时必填，必须是明确的最终用户。个人飞书 OAuth 必须使用经渠道验证的 feishu: 身份。",
      "maxLength": 512
    }
  },
  "required": [
    "provider_id",
    "mode"
  ],
  "additionalProperties": false,
  "description": "静态 env 是写入秘密，提交后应从客户端内存清除。非静态 Provider 不接受 env。",
  "allOf": [
    {
      "if": {
        "properties": {
          "mode": {
            "const": "user"
          }
        }
      },
      "then": {
        "required": [
          "user_id"
        ],
        "properties": {
          "user_id": {
            "minLength": 1
          }
        }
      }
    },
    {
      "if": {
        "properties": {
          "mode": {
            "const": "project"
          }
        }
      },
      "then": {
        "properties": {
          "user_id": {
            "maxLength": 0
          }
        }
      }
    }
  ]
}
```

## CLIConnectionPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/CLIConnection"
      }
    },
    "has_more": {
      "type": "boolean",
      "const": false
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false,
  "description": "当前一次返回全部可见记录，按 ID 排序，has_more 固定 false；无 limit/cursor，客户端不要构造续读游标。"
}
```

## CLIAuthSession

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "connection_id": {
      "type": "string"
    },
    "connect_url": {
      "type": "string",
      "description": "十分钟有效、只能开始一次的 bearer capability。不要记录、缓存、交给模型或写入前端持久存储。",
      "format": "uri"
    },
    "expires_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "connection_id",
    "connect_url",
    "expires_at"
  ],
  "additionalProperties": false,
  "description": "每次 POST 返回新的授权能力；有意不提供幂等重放，避免重放已消费入口或持久保存 bearer 链接。"
}
```

## CLIAuthProvider

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string",
      "description": "授权提供方 ID，项目内唯一。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$"
    },
    "label": {
      "type": "string",
      "maxLength": 256
    },
    "kind": {
      "type": "string",
      "enum": [
        "static_env",
        "cli_profile",
        "feishu_oauth",
        "unsupported"
      ]
    },
    "environment_id": {
      "type": "string",
      "description": "cli_profile 的执行环境。省略时采用项目默认环境；无默认时仅在部署启用 local 时使用 local。"
    },
    "login_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "status_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "logout_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "profile_env": {
      "type": "string",
      "description": "可选 CLI 专用 Profile 目录变量名；HOME/XDG 由服务设置，禁止覆盖 PATH/CCLOW_/LD_/DYLD_/PYTHON 等保留环境变量。",
      "pattern": "^(?:[A-Z][A-Z0-9_]{0,95})?$"
    },
    "feishu_binding_id": {
      "type": "string",
      "description": "feishu_oauth 必填；同项目有效飞书渠道 Binding，复用 AppID 与应用秘密引用。"
    },
    "scopes": {
      "type": "array",
      "items": {
        "type": "string",
        "description": "单个 OAuth scope，不含空白；需要刷新时申请 offline_access。",
        "maxLength": 256
      },
      "maxItems": 128
    },
    "token_env": {
      "type": "string",
      "description": "UAT 注入变量；默认 LARKSUITE_CLI_USER_ACCESS_TOKEN。"
    },
    "app_id_env": {
      "type": "string",
      "description": "AppID 注入变量；默认 LARKSUITE_CLI_APP_ID。"
    }
  },
  "required": [
    "id",
    "kind"
  ],
  "additionalProperties": false,
  "description": "项目授权方式配置。Provider 不包含账号凭证；cli_profile 必须提供 login/status/logout 三组 argv。unsupported 明确表示不支持的桌面/TTY 专用流程。 cli_profile 需要实时浏览器/设备指令时，登录适配器输出专用 CCLOW_AUTH_INSTRUCTION JSON 行；普通输出不会直接流入日志。",
  "allOf": [
    {
      "if": {
        "properties": {
          "kind": {
            "const": "cli_profile"
          }
        }
      },
      "then": {
        "required": [
          "login_command",
          "status_command",
          "logout_command"
        ]
      }
    },
    {
      "if": {
        "properties": {
          "kind": {
            "const": "feishu_oauth"
          }
        }
      },
      "then": {
        "required": [
          "feishu_binding_id"
        ]
      }
    }
  ]
}
```

## CLIAuthProviderWrite

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string",
      "description": "授权提供方 ID，项目内唯一。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$"
    },
    "label": {
      "type": "string",
      "maxLength": 256
    },
    "kind": {
      "type": "string",
      "enum": [
        "static_env",
        "cli_profile",
        "feishu_oauth",
        "unsupported"
      ]
    },
    "environment_id": {
      "type": "string",
      "description": "cli_profile 的执行环境。省略时采用项目默认环境；无默认时仅在部署启用 local 时使用 local。"
    },
    "login_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "status_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "logout_command": {
      "type": "array",
      "minItems": 1,
      "maxItems": 64,
      "prefixItems": [
        {
          "type": "string",
          "description": "可执行文件绝对路径；Docker 模式为所选镜像/安装挂载内路径。",
          "pattern": "^/"
        }
      ],
      "items": {
        "type": "string",
        "maxLength": 8192
      },
      "description": "argv 数组，无隐式 shell；需要 shell 时显式指定其可执行路径及参数。"
    },
    "profile_env": {
      "type": "string",
      "description": "可选 CLI 专用 Profile 目录变量名；HOME/XDG 由服务设置，禁止覆盖 PATH/CCLOW_/LD_/DYLD_/PYTHON 等保留环境变量。",
      "pattern": "^(?:[A-Z][A-Z0-9_]{0,95})?$"
    },
    "feishu_binding_id": {
      "type": "string",
      "description": "feishu_oauth 必填；同项目有效飞书渠道 Binding，复用 AppID 与应用秘密引用。"
    },
    "scopes": {
      "type": "array",
      "items": {
        "type": "string",
        "description": "单个 OAuth scope，不含空白；需要刷新时申请 offline_access。",
        "maxLength": 256
      },
      "maxItems": 128
    },
    "token_env": {
      "type": "string",
      "description": "UAT 注入变量；默认 LARKSUITE_CLI_USER_ACCESS_TOKEN。"
    },
    "app_id_env": {
      "type": "string",
      "description": "AppID 注入变量；默认 LARKSUITE_CLI_APP_ID。"
    }
  },
  "required": [
    "id",
    "kind"
  ],
  "additionalProperties": false,
  "description": "项目授权方式配置。Provider 不包含账号凭证；cli_profile 必须提供 login/status/logout 三组 argv。unsupported 明确表示不支持的桌面/TTY 专用流程。 cli_profile 需要实时浏览器/设备指令时，登录适配器输出专用 CCLOW_AUTH_INSTRUCTION JSON 行；普通输出不会直接流入日志。",
  "allOf": [
    {
      "if": {
        "properties": {
          "kind": {
            "const": "cli_profile"
          }
        }
      },
      "then": {
        "required": [
          "login_command",
          "status_command",
          "logout_command"
        ]
      }
    },
    {
      "if": {
        "properties": {
          "kind": {
            "const": "feishu_oauth"
          }
        }
      },
      "then": {
        "required": [
          "feishu_binding_id"
        ]
      }
    }
  ]
}
```

## CLIAuthProviderPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/CLIAuthProvider"
      }
    },
    "has_more": {
      "type": "boolean",
      "const": false
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false,
  "description": "当前一次返回全部可见记录，按 ID 排序，has_more 固定 false；无 limit/cursor，客户端不要构造续读游标。"
}
```

## CLIAuthJobRequest

```json
{
  "type": "object",
  "properties": {
    "action": {
      "type": "string",
      "enum": [
        "login",
        "status",
        "logout"
      ]
    }
  },
  "required": [
    "action"
  ],
  "additionalProperties": false
}
```

## CLIAuthInput

```json
{
  "type": "object",
  "properties": {
    "input": {
      "type": "string",
      "minLength": 1,
      "maxLength": 8192,
      "writeOnly": true,
      "description": "一次 stdin 输入；服务追加换行。只在当前主机正在运行的登录任务上有效，绝不持久保存或重放。 提交后普通 CLI 输出不再写入日志，避免回显凭证。"
    }
  },
  "required": [
    "input"
  ],
  "additionalProperties": false
}
```

## CLIAuthSessionCreate

```json
{
  "type": "object",
  "properties": {
    "connection_id": {
      "type": "string",
      "minLength": 1
    }
  },
  "required": [
    "connection_id"
  ],
  "additionalProperties": false,
  "description": "为指定 Feishu OAuth Connection 生成新能力；明确在已撤销账号上创建会将其更新为 pending，旧代次会话仍失效。"
}
```

## SkillProvenance

```json
{
  "type": "object",
  "properties": {
    "kind": {
      "type": "string",
      "enum": [
        "upload",
        "github"
      ]
    },
    "repository": {
      "type": "string",
      "description": "规范化 GitHub 仓库 HTTPS URL。"
    },
    "ref": {
      "type": "string",
      "description": "调用者请求的 branch/tag/commit；省略表示默认 HEAD。"
    },
    "commit": {
      "type": "string",
      "description": "下载前解析出的实际 commit SHA。",
      "pattern": "^[a-f0-9]{40}$"
    },
    "path": {
      "type": "string",
      "description": "所选包在仓库中的相对路径；根包为 .。"
    },
    "content_version": {
      "type": "string",
      "description": "原始包的 SHA-256 内容版本，与资源 alias 独立。",
      "pattern": "^[a-f0-9]{64}$"
    },
    "import_job_id": {
      "type": "string",
      "description": "创建暂存包的管理任务 ID。"
    }
  },
  "required": [
    "kind"
  ],
  "additionalProperties": false,
  "description": "导入来源元数据；无 Token、凭证引用或服务器暂存路径。用于历史包完整性校验。"
}
```

## CLIAuthBinding

```json
{
  "type": "object",
  "properties": {
    "provider_id": {
      "type": "string",
      "description": "授权提供方 ID，项目内唯一。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$"
    },
    "mode": {
      "type": "string",
      "enum": [
        "project",
        "user"
      ]
    },
    "connection_id": {
      "type": "string",
      "description": "project 模式必须明确选择同项目同 Provider 账号；user 模式不得指定其他用户账号。"
    }
  },
  "required": [
    "provider_id",
    "mode"
  ],
  "additionalProperties": false,
  "description": "软件安装、授权账号和 Agent 绑定相互独立。user 在实际工具调用时按 Run 的可信 UserID 查找，绝不回退管理员或项目账号。",
  "allOf": [
    {
      "if": {
        "properties": {
          "mode": {
            "const": "project"
          }
        }
      },
      "then": {
        "required": [
          "connection_id"
        ],
        "properties": {
          "connection_id": {
            "minLength": 1
          }
        }
      }
    },
    {
      "if": {
        "properties": {
          "mode": {
            "const": "user"
          }
        }
      },
      "then": {
        "properties": {
          "connection_id": {
            "maxLength": 0
          }
        }
      }
    }
  ]
}
```

## SkillSource

```json
{
  "type": "object",
  "properties": {
    "path": {
      "type": "string",
      "description": "管理资源相对目录；公开 Skill 读取隐藏该服务器路径。"
    },
    "alias": {
      "type": "string"
    },
    "override": {
      "type": "boolean"
    },
    "provenance": {
      "$ref": "#/components/schemas/SkillProvenance"
    }
  },
  "required": [
    "path"
  ],
  "additionalProperties": false,
  "description": "启动/兼容资源结构。日常导入优先使用 skill-imports，无需填写服务器目录。"
}
```

## SkillImportCandidate

```json
{
  "type": "object",
  "properties": {
    "path": {
      "type": "string",
      "description": "相对于所选导入根目录的包路径，根包为 .。"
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
        "type": "string",
        "pattern": "^[a-f0-9]{64}$"
      },
      "description": "包内相对文件名到 SHA-256 的映射，不包含文件正文。"
    },
    "content_version": {
      "type": "string",
      "pattern": "^[a-f0-9]{64}$"
    },
    "requires": {
      "$ref": "#/components/schemas/SkillRequirements"
    }
  },
  "required": [
    "path",
    "name",
    "description",
    "files",
    "content_version"
  ],
  "additionalProperties": false
}
```

## SkillImportResult

```json
{
  "type": "object",
  "properties": {
    "candidates": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/SkillImportCandidate"
      },
      "maxItems": 128
    },
    "skipped": {
      "type": "array",
      "description": "GitHub 扫描中未通过单包校验的文件。有效候选仍可发布。",
      "maxItems": 128,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "path": {
            "type": "string",
            "description": "仓库相对 SKILL.md 路径。"
          },
          "message": {
            "type": "string"
          }
        },
        "required": [
          "path",
          "message"
        ]
      }
    },
    "source": {
      "$ref": "#/components/schemas/SkillProvenance"
    }
  },
  "required": [
    "candidates",
    "source"
  ],
  "additionalProperties": false,
  "description": "候选预览。多个包不会自动启用；管理员逐项应用。无服务器暂存路径。 完整公开管理结果最多 8 MiB（序列化 UTF-8 JSON）；超限任务明确失败 MANAGEMENT_RESULT_TOO_LARGE，不返回被截断的候选。可缩小 GitHub path 或分批导入。",
  "x-max-serialized-bytes": 8388608
}
```

## SkillImportRequest

```json
{
  "type": "object",
  "properties": {
    "repository": {
      "type": "string",
      "description": "owner/repo 或 https://github.com/owner/repo；只支持 github.com，不能填写任意下载地址。",
      "examples": [
        "acme/agent-skills"
      ]
    },
    "ref": {
      "type": "string",
      "description": "branch、tag 或 commit；支持带斜线的 ref。下载前固定为实际 commit。",
      "maxLength": 1024,
      "examples": [
        "feature/updated-skill"
      ]
    },
    "path": {
      "type": "string",
      "description": "可选仓库相对子目录。递归查找 SKILL.md，留空时扫描整个仓库。路径不能含空段、.、..、反斜线或绝对路径。",
      "examples": [
        "skills"
      ]
    },
    "credential_ref": {
      "type": "string",
      "description": "仅私有仓库需要：本项目密钥库 cli-purpose 引用 secret:<id>。不能填写原始 Token、平台密钥或环境变量。",
      "pattern": "^secret:[A-Za-z0-9_-]+$"
    }
  },
  "required": [
    "repository"
  ],
  "additionalProperties": false
}
```

## PublicSkillImportRequest

```json
{
  "type": "object",
  "properties": {
    "repository": {
      "type": "string",
      "description": "公开 GitHub 仓库的 owner/repo 或 https://github.com/owner/repo。",
      "examples": [
        "acme/agent-skills"
      ]
    },
    "ref": {
      "type": "string",
      "description": "branch、tag 或 commit；支持带斜线的 ref。下载前固定为实际 commit。",
      "maxLength": 1024,
      "examples": [
        "feature/updated-skill"
      ]
    },
    "path": {
      "type": "string",
      "description": "可选仓库相对子目录。递归查找 SKILL.md，留空时扫描整个仓库。路径不能含空段、.、..、反斜线或绝对路径。",
      "examples": [
        "skills"
      ]
    }
  },
  "required": [
    "repository"
  ],
  "additionalProperties": false
}
```

## SkillImportUpload

```json
{
  "type": "object",
  "properties": {
    "file": {
      "type": "string",
      "format": "binary",
      "description": "恰好一个命名 file：ZIP 最大 20 MiB，或单个 SKILL.md 最大 1 MiB。"
    }
  },
  "required": [
    "file"
  ],
  "additionalProperties": false
}
```

## SkillImportApplyRequest

```json
{
  "type": "object",
  "properties": {
    "path": {
      "type": "string",
      "description": "必须与该管理任务已验证的候选 path 完全一致。",
      "minLength": 1
    },
    "id": {
      "type": "string",
      "description": "资源 ID。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9_-]+$"
    },
    "expected_version": {
      "type": "integer",
      "minimum": 0,
      "description": "创建省略/0；更新必须为当前 Skill 资源 version，与内容版本 content_version 不同。"
    }
  },
  "required": [
    "path",
    "id"
  ],
  "additionalProperties": false
}
```

## SkillRestorationRequest

```json
{
  "type": "object",
  "properties": {
    "revision_id": {
      "type": "string",
      "description": "同项目、同 Skill ID 的历史资源修订 ID。",
      "minLength": 1
    },
    "expected_version": {
      "type": "integer",
      "minimum": 1,
      "description": "当前资源 version，必填；通过 CAS 创建新修订，不覆盖历史。"
    }
  },
  "required": [
    "revision_id",
    "expected_version"
  ],
  "additionalProperties": false
}
```

## CLIInstallationRequest

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string",
      "description": "资源 ID。",
      "minLength": 1,
      "maxLength": 96,
      "pattern": "^[A-Za-z0-9_-]+$"
    },
    "environment_id": {
      "type": "string",
      "description": "项目已有执行环境 ID；安装运行在该 local/Docker 环境。",
      "minLength": 1
    },
    "kind": {
      "type": "string",
      "enum": [
        "npm",
        "pip",
        "command"
      ]
    },
    "package": {
      "type": "string",
      "description": "npm/pip 必填，软件包名称。"
    },
    "version": {
      "type": "string",
      "description": "可选固定软件包版本；建议生产显式固定。"
    },
    "install_command": {
      "type": "array",
      "items": {
        "type": "string"
      },
      "minItems": 1,
      "description": "kind=command 必填 argv；工作目录为新建的受控安装版本目录，无隐式 shell。"
    },
    "executable": {
      "type": "string",
      "description": "安装版本目录内的相对可执行位置，例如 bin/tool；pip 在该根目录直接创建 venv，因此同样使用 bin/tool，不需要额外 .venv 前缀。不能逃逸目录。",
      "minLength": 1
    },
    "expected_version": {
      "type": "integer",
      "minimum": 0,
      "description": "新绑定省略/0；更新现有绑定必须等于其当前 version，否则 409 VERSION_CONFLICT。"
    }
  },
  "required": [
    "id",
    "environment_id",
    "kind",
    "executable"
  ],
  "additionalProperties": false,
  "allOf": [
    {
      "if": {
        "properties": {
          "kind": {
            "const": "command"
          }
        }
      },
      "then": {
        "required": [
          "install_command"
        ]
      }
    },
    {
      "if": {
        "properties": {
          "kind": {
            "enum": [
              "npm",
              "pip"
            ]
          }
        }
      },
      "then": {
        "required": [
          "package"
        ]
      }
    }
  ]
}
```

## CLIInstallationResult

```json
{
  "type": "object",
  "properties": {
    "installation_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "environment_id": {
      "type": "string"
    },
    "kind": {
      "type": "string"
    },
    "package": {
      "type": "string"
    },
    "version": {
      "type": "string"
    },
    "actual_version": {
      "type": "string"
    },
    "executable": {
      "type": "string"
    }
  },
  "required": [
    "installation_id",
    "binding_id",
    "environment_id",
    "kind",
    "package",
    "version",
    "actual_version",
    "executable"
  ],
  "additionalProperties": false,
  "description": "成功发布后的安装与 CLI 绑定信息。actual_version 为最长五秒的 --version 尽力探测，不支持时为空并有日志警告；不调用业务命令。executable 为实际发布命令位置。"
}
```

## CLIAuthJobResult

```json
{
  "type": "object",
  "properties": {
    "connection": {
      "$ref": "#/components/schemas/CLIConnection"
    }
  },
  "required": [
    "connection"
  ],
  "additionalProperties": false
}
```

## ManagementJob

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "tenant_id": {
      "type": "string",
      "description": "关联项目 ID。平台任务使用空字符串。"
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
      "type": "string",
      "enum": [
        "cli_install",
        "skill_import",
        "cli_login",
        "cli_status",
        "cli_logout",
        "cli_check"
      ]
    },
    "target_ref": {
      "type": "string"
    },
    "status": {
      "type": "string",
      "enum": [
        "queued",
        "running",
        "canceling",
        "canceled",
        "succeeded",
        "failed",
        "needs_attention"
      ]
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
      "oneOf": [
        {
          "$ref": "#/components/schemas/CLIInstallationResult"
        },
        {
          "$ref": "#/components/schemas/SkillImportResult"
        },
        {
          "$ref": "#/components/schemas/CLIAuthJobResult"
        },
        {
          "$ref": "#/components/schemas/CLIInventory"
        }
      ],
      "description": "成功的公开结果序列化为 UTF-8 JSON 后最多 8 MiB，包含 Skill 全部候选与校验映射。超限不截断，任务终态为 failed，error.code=MANAGEMENT_RESULT_TOO_LARGE，且无 result。",
      "x-max-serialized-bytes": 8388608
    },
    "logs": {
      "type": "string",
      "description": "仅管理员可见的追加日志，上限 64 KiB。cli_profile 登录实时指令需使用 CCLOW_AUTH_INSTRUCTION JSON 标记；普通 stdout/stderr 最多缓冲 16 KiB，成功退出后经最终 Profile 凭证脱敏才输出，失败/中断/输入后不输出。status/logout 输出抑制。",
      "maxLength": 65536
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
    "created_at",
    "logs"
  ],
  "additionalProperties": false,
  "description": "持久管理任务，Operation 字段平铺并增加 logs。Request/Token/租约/owner/epoch 不序列化。执行最多十分钟；已开始但租约/结果丢失进入 needs_attention，绝不自动重放外部命令。与已有 operations 队列分离。"
}
```

## ManagementJobPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/ManagementJob"
      }
    },
    "has_more": {
      "type": "boolean"
    },
    "next_cursor": {
      "type": "string",
      "description": "不透明游标；仅 has_more=true 时有后续页。"
    }
  },
  "required": [
    "items",
    "has_more"
  ],
  "additionalProperties": false,
  "description": "游标分页。"
}
```

## FeishuConnectionStatus

```json
{
  "type": "object",
  "properties": {
    "tenant_id": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "app_id": {
      "type": "string"
    },
    "mode": {
      "type": "string",
      "enum": [
        "websocket",
        "webhook"
      ]
    },
    "status": {
      "type": "string",
      "enum": [
        "connecting",
        "connected",
        "reconnecting",
        "error",
        "disconnected",
        "disabled",
        "webhook"
      ]
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    },
    "last_event_at": {
      "type": "string",
      "format": "date-time"
    },
    "error_code": {
      "type": "string",
      "description": "脱敏诊断 code；无原始凭证、握手 URL、owner 或租约信息。"
    }
  },
  "required": [
    "tenant_id",
    "binding_id",
    "app_id",
    "mode",
    "status"
  ],
  "additionalProperties": false,
  "description": "WebSocket 接收链路诊断；connected 仅表示传输已连接，不保证事件订阅、业务权限或回复 Delivery 已成功。webhook 模式返回 webhook，需结合渠道 checks/事件/Delivery 诊断。"
}
```

## CLIRequirement

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "name": {
      "type": "string",
      "pattern": "^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$"
    },
    "version": {
      "type": "string",
      "maxLength": 128,
      "description": "可选 SemVer 范围，例如 ^1.2.0 或 >=1.0.0 <2.0.0。"
    }
  },
  "required": [
    "name"
  ]
}
```

## SkillRequirements

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "cli": {
      "type": "array",
      "maxItems": 32,
      "items": {
        "$ref": "#/components/schemas/CLIRequirement"
      }
    }
  }
}
```

## CLIToolStatus

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string"
    },
    "name": {
      "type": "string"
    },
    "resolved_path": {
      "type": "string"
    },
    "software_version": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "error_code": {
      "type": "string"
    },
    "fingerprint": {
      "type": "string"
    },
    "command": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "from_root": {
      "type": "boolean"
    },
    "checked_at": {
      "type": "string",
      "format": "date-time"
    }
  },
  "required": [
    "id",
    "name",
    "command",
    "status",
    "checked_at"
  ]
}
```

## CLIInventory

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "node_id": {
      "type": "string"
    },
    "environment_id": {
      "type": "string"
    },
    "driver": {
      "type": "string"
    },
    "cli_root": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "error_code": {
      "type": "string"
    },
    "checked_at": {
      "type": "string",
      "format": "date-time"
    },
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/CLIToolStatus"
      }
    }
  },
  "required": [
    "node_id",
    "environment_id",
    "driver",
    "status",
    "items"
  ],
  "description": "当前节点、执行环境的缓存检查结果。GET 不执行命令。status=unchecked/checked/check_failed；软件可用与账号已授权无关。"
}
```

## SkillCLIDependency

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "name": {
      "type": "string"
    },
    "version": {
      "type": "string"
    },
    "actual_version": {
      "type": "string"
    },
    "binding_id": {
      "type": "string"
    },
    "status": {
      "type": "string"
    },
    "error_code": {
      "type": "string"
    },
    "authorization_configured": {
      "type": "boolean"
    },
    "authorization_status": {
      "type": "string",
      "description": "项目账号状态，或 per_user。仅表示已保存的连接状态。"
    }
  },
  "required": [
    "name",
    "status",
    "authorization_configured"
  ]
}
```

## SkillDependencies

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "skill_id": {
      "type": "string"
    },
    "content_version": {
      "type": "string"
    },
    "environment_id": {
      "type": "string"
    },
    "node_id": {
      "type": "string"
    },
    "checked_at": {
      "type": "string",
      "format": "date-time"
    },
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/SkillCLIDependency"
      }
    }
  },
  "required": [
    "skill_id",
    "content_version",
    "environment_id",
    "items"
  ]
}
```

## PlatformSkillWrite

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "source_project": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "source_skill": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "source_revision_id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    }
  },
  "required": [
    "source_project",
    "source_skill"
  ]
}
```

## PlatformSkill

```json
{
  "type": "object",
  "additionalProperties": false,
  "required": [
    "id",
    "scope",
    "revision_id",
    "version",
    "name",
    "description",
    "content_version"
  ],
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "source_project": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "source_skill": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "scope": {
      "const": "platform"
    },
    "revision_id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "version": {
      "type": "integer"
    },
    "name": {
      "type": "string"
    },
    "description": {
      "type": "string"
    },
    "content_version": {
      "type": "string",
      "pattern": "^[0-9a-f]{64}$"
    },
    "cli_requirements": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/CLIRequirement"
      }
    },
    "provenance": {
      "$ref": "#/components/schemas/SkillProvenance"
    },
    "retired": {
      "type": "boolean"
    },
    "source": {
      "const": "managed"
    },
    "created_at": {
      "type": "string",
      "format": "date-time"
    },
    "updated_at": {
      "type": "string",
      "format": "date-time"
    }
  }
}
```

## PlatformSkillRef

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "revision_id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    }
  },
  "required": [
    "id",
    "revision_id"
  ]
}
```

## PlatformSkillGroup

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "name": {
      "type": "string",
      "minLength": 1,
      "maxLength": 128,
      "pattern": "\\S"
    },
    "skills": {
      "type": "array",
      "minItems": 1,
      "maxItems": 128,
      "uniqueItems": true,
      "description": "按组内顺序排列的固定公共 Skill 修订。每个 Skill ID 只能出现一次。",
      "items": {
        "$ref": "#/components/schemas/PlatformSkillRef"
      }
    },
    "scope": {
      "const": "platform"
    },
    "version": {
      "type": "integer",
      "minimum": 1
    },
    "revision_id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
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
    "name",
    "skills",
    "scope",
    "version",
    "revision_id",
    "retired",
    "created_at",
    "updated_at"
  ]
}
```

## PlatformSkillGroupWrite

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "name": {
      "type": "string",
      "minLength": 1,
      "maxLength": 128,
      "pattern": "\\S"
    },
    "skills": {
      "type": "array",
      "minItems": 1,
      "maxItems": 128,
      "uniqueItems": true,
      "description": "按组内顺序排列的固定公共 Skill 修订。每个 Skill ID 只能出现一次。",
      "items": {
        "$ref": "#/components/schemas/PlatformSkillRef"
      }
    }
  },
  "required": [
    "id",
    "name",
    "skills"
  ]
}
```

## PlatformSkillGroupPatch

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "id": {
      "type": "string",
      "pattern": "^[A-Za-z0-9_-]{1,96}$"
    },
    "name": {
      "type": "string",
      "minLength": 1,
      "maxLength": 128,
      "pattern": "\\S"
    },
    "skills": {
      "type": "array",
      "minItems": 1,
      "maxItems": 128,
      "uniqueItems": true,
      "description": "按组内顺序排列的固定公共 Skill 修订。每个 Skill ID 只能出现一次。",
      "items": {
        "$ref": "#/components/schemas/PlatformSkillRef"
      }
    }
  }
}
```

## AdminAssistantTurn

```json
{
  "type": "object",
  "additionalProperties": false,
  "required": [
    "model_id",
    "messages"
  ],
  "properties": {
    "model_id": {
      "type": "string",
      "description": "已启用的公共模型资源 ID。"
    },
    "messages": {
      "type": "array",
      "minItems": 1,
      "maxItems": 40,
      "description": "当前会话的可见文本，最后一条必须是 user。每条最多 12 KiB UTF-8，总计最多 48 KiB。",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": [
          "role",
          "content"
        ],
        "properties": {
          "role": {
            "type": "string",
            "enum": [
              "user",
              "assistant"
            ]
          },
          "content": {
            "type": "string",
            "minLength": 1
          }
        }
      }
    }
  }
}
```

## SharedCLIInstallation

```json
{
  "type": "object",
  "additionalProperties": false,
  "required": [
    "id"
  ],
  "properties": {
    "id": {
      "type": "string",
      "enum": [
        "lark-cli"
      ],
      "description": "公共安装目录中可托管的 CLI。"
    },
    "version": {
      "type": "string",
      "maxLength": 128,
      "description": "可选精确 SemVer。省略时优先复用公共目录当前版本，缺失时安装稳定版。"
    }
  }
}
```
