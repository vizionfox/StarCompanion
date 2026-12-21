#!/usr/bin/env python3
"""Turn CIG's .proto files into internal/telemetry/schema.json.

Run this after replacing the files in proto/ with those of a new game release:
    pip install grpcio-tools
    python tools/gen_schema.py
"""
import json, os, pathlib, tempfile
from google.protobuf import descriptor_pb2 as d
from grpc_tools import protoc

root = pathlib.Path(__file__).resolve().parent.parent
files = sorted(str(p.relative_to(root / "proto")) for p in (root / "proto").rglob("*.proto"))
fd, tmp = tempfile.mkstemp()
os.close(fd)
if protoc.main(["protoc", f"-I{root/'proto'}", f"--descriptor_set_out={tmp}", *files]):
    raise SystemExit("protoc failed")
fds = d.FileDescriptorSet.FromString(pathlib.Path(tmp).read_bytes())
os.unlink(tmp)
F = d.FieldDescriptorProto
messages, enums = {}, {}


def enum(prefix, e):
    names = [v.name for v in e.value]
    common = os.path.commonprefix(names)
    common = common[: common.rfind("_") + 1]
    enums[f"{prefix}.{e.name}"] = {str(v.number): v.name[len(common):].lower() for v in e.value}


def message(prefix, m):
    full = f"{prefix}.{m.name}"
    out = {}
    for f in m.field:
        t = F.Type.Name(f.type)[5:].lower()
        item = {"name": f.name, "type": t}
        if f.type_name:
            item["ref"] = f.type_name.lstrip(".")
        if f.label == F.LABEL_REPEATED:
            item["repeated"] = True
        if f.proto3_optional:
            item["optional"] = True
        out[str(f.number)] = item
    messages[full] = out
    for n in m.nested_type:
        message(full, n)
    for e in m.enum_type:
        enum(full, e)


for f in fds.file:
    for m in f.message_type:
        message(f.package, m)
    for e in f.enum_type:
        enum(f.package, e)

dest = root / "internal/telemetry/schema.json"
dest.write_text(json.dumps({"messages": messages, "enums": enums}, indent=1, sort_keys=True) + "\n")
print(f"{dest.relative_to(root)}: {len(messages)} messages, {len(enums)} enums")
