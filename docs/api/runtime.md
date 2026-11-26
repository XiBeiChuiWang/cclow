# cclow 应用运行接口明细

协议约定见 [标准接口说明](README.md)。本清单与同目录 JSON 契约同步生成。

## GET /healthz

Process liveness

鉴权：公开。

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
            "status": {
              "type": "string"
            }
          },
          "required": [
            "status"
          ],
          "additionalProperties": false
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

## GET /readyz

MySQL readiness

鉴权：公开。

200 ready or 503 unavailable. Protect operational endpoints at ingress.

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
            "status": {
              "type": "string"
            }
          },
          "required": [
            "status"
          ],
          "additionalProperties": false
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

## GET /openapi.json

This API contract

鉴权：公开。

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

## GET /v1/info

Capabilities and limits

鉴权：应用/用户身份。

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Info"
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

## GET /v1/catalog/agents

Allowed agents

鉴权：应用/用户身份。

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
                "$ref": "#/components/schemas/Agent"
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

## GET /v1/catalog/agents/{agent_id}

Allowed agent

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `agent_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Agent"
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

## POST /v1/conversations

Create or resolve conversation

鉴权：应用/用户身份。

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
        "$ref": "#/components/schemas/CreateConversation"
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
          "$ref": "#/components/schemas/Conversation"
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

## GET /v1/conversations

List allowed conversations

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |
| `external_context_key` | query | 否 | `{"type": "string"}` |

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

## GET /v1/conversations/{conversation_id}

Get conversation

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Conversation"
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

## PATCH /v1/conversations/{conversation_id}

Update title, metadata or archive status

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `If-Match` | header | 是 | `{"type": "string"}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/merge-patch+json": {
      "schema": {
        "$ref": "#/components/schemas/ConversationPatch"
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
          "$ref": "#/components/schemas/Conversation"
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

## GET /v1/conversations/{conversation_id}/messages

Committed messages in ascending sequence

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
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

## GET /v1/conversations/{conversation_id}/snapshot

Consistent conversation snapshot

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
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

## POST /v1/conversations/{conversation_id}/runs

Submit durable asynchronous run

鉴权：应用/用户身份。

Acknowledged after MySQL commit. Input remains outside model history until this run is admitted. HTTP or SSE disconnect never cancels a run.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CreateRun"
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
          "$ref": "#/components/schemas/Run"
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

## GET /v1/runs

List allowed runs

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `cursor` | query | 否 | `{"type": "string"}` |
| `conversation_id` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `status` | query | 否 | `{"type": "string"}` |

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

## GET /v1/runs/{run_id}

Get run

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
| `run_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Run"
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

## POST /v1/runs/{run_id}/cancellations

Request cancellation

鉴权：应用/用户身份。

Terminal results are preserved. No external side effect rollback is promised.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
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
          "$ref": "#/components/schemas/Run"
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

## GET /v1/conversations/{conversation_id}/events

Replay durable facts in sequence

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
| `after_event_id` | query | 否 | `{"type": "string"}` |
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

## GET /v1/conversations/{conversation_id}/events/stream

Replay facts and observe live progress

鉴权：应用/用户身份。

Durable IDs are conversation_id:seq (seq serialized as decimal string). Transient deltas and stream.ready/error controls have no ID. Resume only from the last durable ID; reconcile snapshot after reconnect. Slow clients reconnect; disconnect does not cancel the run. Transient progress is best effort and can precede replayed facts. Reverse proxies must disable buffering. Send Authorization: Bearer in headers; browser clients should use fetch streaming when custom authorization headers are needed. Cursor is exclusive; query/header cursors must agree. Invalid or unauthorized requests return problem JSON before opening the stream. Heartbeats are comments approximately every 10 seconds. The stream remains open after a run finishes because it belongs to the conversation. Ignore unknown event types; transient frames must not inherit a durable ID from the previous frame. See docs/http-sse-integration.md.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `after_event_id` | query | 否 | `{"type": "string"}` |
| `Last-Event-ID` | header | 否 | `{"type": "string"}` |
| `Accept` | header | 否 | `{"type": "string", "const": "text/event-stream"}` |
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

## GET /v1/artifacts

List visible artifacts

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `conversation_id` | query | 否 | `{"type": "string"}` |
| `run_id` | query | 否 | `{"type": "string"}` |
| `media_type` | query | 否 | `{"type": "string"}` |
| `binding_id` | query | 否 | `{"type": "string"}` |
| `agent_id` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |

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

## GET /v1/artifacts/{artifact_id}

Artifact metadata

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `artifact_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Artifact"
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

## GET /v1/artifacts/{artifact_id}/content

Download immutable artifact

鉴权：应用/用户身份。

Authenticated attachment; single byte ranges including suffix ranges. Ownership and credential Agent/Binding constraints apply. No host path or public permanent URL is exposed.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Range` | header | 否 | `{"type": "string"}` |
| `If-Range` | header | 否 | `{"type": "string"}` |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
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

## POST /v1/conversations/{conversation_id}/compactions

Queue one explicit summary checkpoint after existing conversation work

鉴权：应用/用户身份。

Shares FIFO and the conversation lease. No user/assistant message is created. Summary and successful operation completion commit atomically. A checkpoint reports its actual covered boundary; very large imported histories may need additional checkpoints.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
| `conversation_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/CreateCompaction"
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
    },
    "headers": {
      "Location": {
        "schema": {
          "type": "string"
        },
        "description": "/v1/operations/{id}"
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

## GET /v1/conversations/{conversation_id}/compactions

List immutable summary checkpoints without deleting original history

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `cursor` | query | 否 | `{"type": "string"}` |
| `limit` | query | 否 | `{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}` |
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

## GET /v1/conversations/{conversation_id}/compactions/{compaction_id}

Get committed summary and coverage boundary

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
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

## GET /v1/operations/{operation_id}

Get operation state and result

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `If-None-Match` | header | 否 | `{"type": "string"}` |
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

## POST /v1/operations/{operation_id}/cancellations

Cancel a supported operation without deleting committed history

鉴权：应用/用户身份。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "minLength": 1, "maxLength": 256}` |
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

## POST /ingress/v1/webhooks/{binding_id}/events

Accept a signed standard channel event after durable storage

鉴权：入口协议校验。

HMAC-SHA256 v1 over cclow-ingress-v1
 + timestamp + 
 + binding_id + 
 + event_id + 
 + raw_body, 300-second clock window. Event header must equal source_request_id; binding fixes tenant/Agent and output target.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `X-Cclow-Event-Id` | header | 是 | `{"type": "string"}` |
| `X-Cclow-Timestamp` | header | 是 | `{"type": "string"}` |
| `X-Cclow-Key-Id` | header | 是 | `{"type": "string"}` |
| `X-Cclow-Signature` | header | 是 | `{"type": "string"}` |
| `binding_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
        "$ref": "#/components/schemas/WebhookEnvelope"
      }
    }
  }
}
```

返回定义：

```json
{
  "202": {
    "description": "Durably queued or existing event Run",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/Run"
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

## POST /ingress/v1/feishu/{binding_id}/events

Receive Feishu verification challenges and authenticated v2 events

鉴权：入口协议校验。

Feishu protocol, not the standard Webhook envelope. Binding fixes tenant, app and Agent. Signed encrypted events use raw body verification; plaintext/challenge requires Verification Token. Message identity deduplicates input; explicit thread_id isolates topics. 仅用于 mode=webhook（省略 mode 的旧配置同义）。websocket Binding 不接受 HTTP 消息入口；官方 SDK 长连接走同一持久队列、消息去重与文本 Delivery，不新增 SSE/流式卡片。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `X-Lark-Request-Timestamp` | header | 否 | `{"type": "string"}` |
| `X-Lark-Request-Nonce` | header | 否 | `{"type": "string"}` |
| `X-Lark-Signature` | header | 否 | `{"type": "string"}` |
| `binding_id` | path | 是 | `{"type": "string", "minLength": 1}` |

请求定义：

```json
{
  "required": true,
  "content": {
    "application/json": {
      "schema": {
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
    "description": "Verified challenge or durably accepted/ignored event",
    "content": {
      "application/json": {
        "schema": {
          "oneOf": [
            {
              "type": "object",
              "properties": {
                "challenge": {
                  "type": "string"
                }
              },
              "required": [
                "challenge"
              ]
            },
            {
              "type": "object",
              "properties": {
                "code": {
                  "const": 0
                }
              },
              "required": [
                "code"
              ]
            }
          ]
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

## POST /v1/files

Upload one immutable input file

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. One multipart file <=20 MiB, optional binding_id/agent_id. Capacity and request identity are reserved durably before blob publication. 429 writes no blob. Interrupted publication leaves an uploading reservation counted against capacity; retry identical content/key or delete it. 201 returns only ready files.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |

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
            "format": "binary",
            "description": "One named file, at most 20 MiB."
          },
          "binding_id": {
            "type": "string",
            "description": "Optional explicit binding/Agent sharing scope; otherwise visible to uploading subject and tenant configuration credentials."
          },
          "agent_id": {
            "type": "string",
            "description": "Optional Agent within binding; requires binding_id."
          }
        },
        "required": [
          "file"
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
          "$ref": "#/components/schemas/InputFile"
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

## GET /v1/files

Read or cancel scoped input files

鉴权：应用/用户身份。

Lists visible ready and uploading file metadata; no host paths or internal blob identities. Uploading reservations may be retried with original request identity or deleted.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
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
                "$ref": "#/components/schemas/InputFile"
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

## GET /v1/files/{file_id}

Read or cancel scoped input files

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `file_id` | path | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "Success",
    "content": {
      "application/json": {
        "schema": {
          "$ref": "#/components/schemas/InputFile"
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

## DELETE /v1/files/{file_id}

Read or cancel scoped input files

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `Idempotency-Key` | header | 是 | `{"type": "string", "maxLength": 256}` |
| `file_id` | path | 是 | `{"type": "string", "minLength": 1}` |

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

## GET /v1/files/{file_id}/content

Read or cancel scoped input files

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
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

## GET /v1/runs/{run_id}/tool-invocations

Read bounded execution diagnostics

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `limit` | query | 否 | `{"type": "integer", "default": 20, "minimum": 1, "maximum": 100}` |
| `cursor` | query | 否 | `{"type": "string"}` |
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

## GET /v1/tool-invocations/{invocation_id}

Read bounded execution diagnostics

鉴权：应用/用户身份。

Requires app_runtime or tenant_config. Private model reasoning, tool arguments/stdout and host paths are absent from diagnostic views.

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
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

## GET /v1/cli-connections

列出当前用户自己的 CLI 授权账号

鉴权：应用/用户身份。

必须是 app_runtime 且有可信 UserID。只返回本用户 user-mode 账号，不返回项目账号、管理员或其他用户账号。服务 Key 无最终用户时 403。当前一次返回按 ID 排序的全部可见记录、has_more=false，无 limit/cursor。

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

## POST /v1/cli-connections

创建当前用户自己的静态或 Profile 授权账号

鉴权：应用/用户身份。

mode 和 user_id 由可信身份固定；请求体若带这两项会拒绝。只提供 provider_id、label、static_env 所需写入 env。不能获取管理权限或为其他人授权。秘密加密、不返回；同幂等键复用公开元数据，当前无 Idempotency-Replayed 标记，也无 Location/单项 GET。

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

## POST /v1/cli-connections/{connection_id}/revocations

撤销当前用户自己的授权账号

鉴权：应用/用户身份。

仅当前可信 UserID 的 user-mode 账号；跨用户/项目或非 user-mode 返回 404。无请求体；撤销立即阻止后续工具调用，旧会话失效。元数据幂等重放，当前无 Idempotency-Replayed 标记。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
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

## POST /v1/cli-auth-sessions

为当前用户生成新的飞书 OAuth 授权入口

鉴权：应用/用户身份。

按可信 UserID 创建/复用本人的 pending Connection；请求只指定 provider_id，不能选择账号归属。仅支持已验证飞书发送人对应的用户身份，回调校验 open_id 与发起人一致。每次返回新的十分钟能力，不要求 Idempotency-Key、不缓存/重放，最多每项目 1000 个未结束会话。群聊业务 Run 不会注入个人凭证，需引导私聊完成授权。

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

## GET /connect/v1/sessions/{session_id}

消费一次性 capability 并跳转飞书授权页

鉴权：公开。

公开 capability 入口，不使用或注入管理员/应用 Key。token 与 session_id 必须匹配且未过期，开始授权只消费一次；绑定账号代次，撤销后旧会话失效。302 Location 指向飞书授权页并携带 state/PKCE。不可收藏、记录或自动重复预取该 bearer URL。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `session_id` | path | 是 | `{"type": "string", "minLength": 1}` |
| `token` | query | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "302": {
    "description": "成功",
    "headers": {
      "Location": {
        "schema": {
          "type": "string",
          "format": "uri"
        },
        "description": "飞书授权页。"
      },
      "Referrer-Policy": {
        "schema": {
          "const": "no-referrer"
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

## GET /connect/v1/callback

消费 OAuth state 并完成授权

鉴权：公开。

仅由飞书浏览器重定向使用；state 十分钟有效、单次消费并绑定项目、账号代次、发起人，Token 交换前即消费。服务端通过当前 OAuth v3 form token/refresh 端点交换，校验 user_info open_id 与个人发起人一致，随后加密保存 Token。错误返回 Problem，成功为最小 HTML，无 Token。公开入口不需要应用/管理员 Key。个人身份不匹配 400 CLI_OAUTH_IDENTITY_MISMATCH。

| 参数 | 位置 | 必填 | 定义 |
| --- | --- | --- | --- |
| `state` | query | 是 | `{"type": "string", "minLength": 1}` |
| `code` | query | 是 | `{"type": "string", "minLength": 1}` |

返回定义：

```json
{
  "200": {
    "description": "成功",
    "content": {
      "text/html": {
        "schema": {
          "type": "string"
        }
      }
    },
    "headers": {
      "Referrer-Policy": {
        "schema": {
          "const": "no-referrer"
        }
      },
      "Content-Security-Policy": {
        "schema": {
          "const": "default-src 'none'; frame-ancestors 'none'"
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

## Conversation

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
    "purpose": {
      "const": "business"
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

## Run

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

## CreateConversation

```json
{
  "type": "object",
  "properties": {
    "binding_id": {
      "type": "string"
    },
    "agent_id": {
      "type": "string"
    },
    "external_context_key": {
      "type": "string",
      "maxLength": 512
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
    "binding_id"
  ],
  "additionalProperties": false
}
```

## CreateRun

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
    },
    "delivery_endpoint_id": {
      "type": "string",
      "description": "Only a preconfigured endpoint allowed by this binding. Default output applies when omitted."
    }
  },
  "required": [
    "source_request_id",
    "input"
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
        "$ref": "#/components/schemas/Conversation"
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
        "$ref": "#/components/schemas/Run"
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
      "$ref": "#/components/schemas/Conversation"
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
        "$ref": "#/components/schemas/Run"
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

## Agent

```json
{
  "type": "object",
  "properties": {
    "id": {
      "type": "string"
    },
    "binding_ids": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "input_types": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "max_steps": {
      "type": "integer"
    },
    "max_run_seconds": {
      "type": "integer"
    }
  },
  "required": [
    "id",
    "binding_ids",
    "input_types",
    "max_steps",
    "max_run_seconds"
  ],
  "additionalProperties": false
}
```

## Info

```json
{
  "type": "object",
  "properties": {
    "api_version": {
      "type": "string",
      "enum": [
        "v1"
      ]
    },
    "event_schema_version": {
      "type": "integer",
      "enum": [
        1
      ]
    },
    "features": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "subject_types": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "pagination": {
      "type": "object",
      "properties": {
        "default_limit": {
          "type": "integer"
        },
        "max_limit": {
          "type": "integer"
        }
      }
    },
    "idempotency_retention": {
      "type": "string"
    },
    "limits": {
      "type": "object",
      "additionalProperties": {
        "type": "integer"
      }
    },
    "runtime_limits": {
      "$ref": "#/components/schemas/RuntimeLimits"
    }
  },
  "required": [
    "api_version",
    "event_schema_version",
    "features",
    "subject_types",
    "pagination",
    "idempotency_retention",
    "limits",
    "runtime_limits"
  ],
  "additionalProperties": false
}
```

## Artifact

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

## ArtifactPage

```json
{
  "type": "object",
  "properties": {
    "items": {
      "type": "array",
      "items": {
        "$ref": "#/components/schemas/Artifact"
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

## CreateCompaction

```json
{
  "type": "object",
  "properties": {
    "focus": {
      "type": "string",
      "maxLength": 4096
    }
  },
  "additionalProperties": false
}
```

## WebhookEnvelope

```json
{
  "type": "object",
  "properties": {
    "source_request_id": {
      "type": "string",
      "minLength": 1,
      "maxLength": 256
    },
    "conversation_key": {
      "type": "string",
      "minLength": 1,
      "maxLength": 512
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
    "conversation_key",
    "input"
  ],
  "additionalProperties": false
}
```

## InputFile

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

## ConversationPatch

```json
{
  "additionalProperties": false,
  "properties": {
    "metadata": {
      "additionalProperties": {},
      "type": [
        "object",
        "null"
      ]
    },
    "status": {
      "enum": [
        "active",
        "archived"
      ]
    },
    "title": {
      "type": [
        "string",
        "null"
      ]
    }
  },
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
    }
  },
  "required": [
    "provider_id"
  ],
  "additionalProperties": false,
  "description": "静态 env 是写入秘密，提交后应从客户端内存清除。非静态 Provider 不接受 env。 仅接收具有可信 UserID 的 app_runtime；mode 固定 user、owner 固定当前用户。服务 Key 无最终用户身份时返回 403；不得通过普通请求头自填 user_id。"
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

## CLIAuthSessionCreate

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
    }
  },
  "required": [
    "provider_id"
  ],
  "additionalProperties": false,
  "description": "仅 Feishu OAuth。按可信 UserID 创建/复用自己的账号；不能选择 user_id、project mode 或其他 connection_id。"
}
```
