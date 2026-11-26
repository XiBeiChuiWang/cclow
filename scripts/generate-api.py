#!/usr/bin/env python3
"""Build each contract from its own declarations; never import the other domain."""
import argparse
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument('--check', action='store_true')
args = parser.parse_args()
outputs = {}
for domain in ('runtime', 'admin'):
    folder = ROOT / 'docs/api' / domain
    doc = json.loads((folder / 'document.json').read_text())
    doc['paths'] = json.loads((folder / 'paths.json').read_text())
    doc['components'] = json.loads((folder / 'components.json').read_text())
    outputs[ROOT / f'docs/api/{domain}.json'] = json.dumps(doc, ensure_ascii=False, indent=2) + '\n'
    if domain == 'runtime':
        outputs[ROOT / 'docs/api/openapi.json'] = outputs[ROOT / f'docs/api/{domain}.json']
    else:
        names = {'model-profiles': 'ModelProfile', 'secrets': 'Secret', 'agents': 'AgentDefinition',
                 'environments': 'Environment', 'cli-bindings': 'CLIBinding', 'skills': 'Skill',
                 'mcp-servers': 'MCPServer', 'knowledge-sources': 'KnowledgeSource',
                 'process-tools': 'ProcessTool', 'channel-bindings': 'ChannelBinding',
                 'webhook-endpoints': 'WebhookEndpoint', 'tenant': 'Tenant', 'schedules': 'ScheduleDefinition'}
        schemas = doc['components']['schemas']
        def expand(value):
            if isinstance(value, dict):
                if '$ref' in value:
                    return expand(schemas[value['$ref'].split('/')[-1]])
                return {k: expand(v) for k, v in value.items()}
            if isinstance(value, list):
                return [expand(v) for v in value]
            return value
        fields = {kind: expand(schemas[name if kind == 'schedules' else name + 'Write']) for kind, name in names.items()}
        outputs[ROOT / 'web/src/config-schema.json'] = json.dumps(fields, ensure_ascii=False, indent=2) + '\n'
for path, content in outputs.items():
    if args.check:
        if not path.exists() or path.read_text() != content:
            raise SystemExit(f'Generated contract is stale: {path.relative_to(ROOT)}')
    else:
        path.write_text(content)
print('Independent runtime/admin contracts and management form schemas are current.')

# Human-readable reference is generated from the same domain-owned declarations.
for domain in ('runtime', 'admin'):
    doc = json.loads(outputs[ROOT / f'docs/api/{domain}.json'])
    lines = [f'# cclow {"应用运行" if domain == "runtime" else "管理"}接口明细', '',
             '协议约定见 [标准接口说明](README.md)。本清单与同目录 JSON 契约同步生成。', '']
    for path, methods in doc['paths'].items():
        for method, op in methods.items():
            lines += [f'## {method.upper()} {path}', '', op['summary'], '',
                      '鉴权：' + ('管理员' if domain == 'admin' else ('应用/用户身份' if path.startswith('/v1/') else '入口协议校验' if path.startswith('/ingress/') else '公开')) + '。', '']
            if op.get('description'):
                lines += [op['description'], '']
            if op.get('parameters'):
                lines += ['| 参数 | 位置 | 必填 | 定义 |', '| --- | --- | --- | --- |']
                for p in op['parameters']:
                    lines.append(f'| `{p["name"]}` | {p["in"]} | {"是" if p.get("required") else "否"} | `{json.dumps(p.get("schema", {}), ensure_ascii=False)}` |')
                lines += ['']
            if op.get('requestBody'):
                lines += ['请求定义：', '', '```json', json.dumps(op['requestBody'], ensure_ascii=False, indent=2), '```', '']
            lines += ['返回定义：', '', '```json', json.dumps(op['responses'], ensure_ascii=False, indent=2), '```', '']
    lines += ['# 数据结构', '']
    for name, schema in doc['components']['schemas'].items():
        lines += [f'## {name}', '', '```json', json.dumps(schema, ensure_ascii=False, indent=2), '```', '']
    path = ROOT / f'docs/api/{domain}.md'
    content = '\n'.join(lines)
    if args.check:
        if not path.exists() or path.read_text() != content:
            raise SystemExit(f'Generated reference is stale: {path.relative_to(ROOT)}')
    else:
        path.write_text(content)
