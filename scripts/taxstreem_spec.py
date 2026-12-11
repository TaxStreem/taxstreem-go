"""
Reads the TaxStreem API's OpenAPI description into the list of operations the SDK generators write out.

Shared by the generators in taxstreem-node, taxstreem-python, taxstreem-go and taxstreem-java, so every SDK names
things the same way:

  product   the operationId's first lowercase word: fluxValidateRc -> flux, pitCreateSession -> pit
  method    the rest of the operationId: fluxValidateRc -> ValidateRc (each language cases it its own way)

Usage from a generator:  ops = load_operations(spec_source)  where spec_source is a file path or an https URL.
"""
from __future__ import annotations

import json
import re
import urllib.request
from dataclasses import dataclass, field
from typing import Any

DEFAULT_SPEC = "https://api.taxstreem.com/v1/openapi.json"

# The order products appear in the SDKs, and how each is described there.
PRODUCTS: dict[str, str] = {
    "flux": "Flux: VAT, WHT and CIT returns with the NRS; PIT, PAYE, WHT and annual returns with LIRS.",
    "numen": "Numen: the tax treatment of transactions, CIT computations and PIT filing packs.",
    "prism": "Prism: supplier invoices read and checked, with the VAT and WHT on each line.",
    "einvoicing": "E-invoicing: invoices validated, signed and cleared with the NRS.",
    "pit": "Hosted PIT: sessions on the page where a person files their personal income tax.",
    "countev": "Countev: items, stock and sales for each merchant.",
    "atlas": "Atlas: double-entry books, reports and financial statements for each merchant.",
    "connect": "Connect with TaxStreem: act for businesses that connected your app.",
}


@dataclass
class Param:
    name: str
    required: bool
    description: str
    schema: dict[str, Any]


@dataclass
class Operation:
    operation_id: str
    product: str
    method_name: str          # "ValidateRc": PascalCase, the generator cases it
    http_method: str          # "GET"
    path: str                 # "/v1/flux/validate/rc/{rc}"
    summary: str
    description: str
    deprecated: bool
    path_params: list[Param] = field(default_factory=list)
    query_params: list[Param] = field(default_factory=list)
    has_body: bool = False
    body_required: bool = False
    body_schema: dict[str, Any] | None = None
    idempotency: str = "none"  # none | optional | required
    retry_safe: bool = False   # a retry cannot do the work twice
    prices: list[str] = field(default_factory=list)


def read_spec(source: str = DEFAULT_SPEC) -> dict[str, Any]:
    if re.match(r"^https?://", source):
        with urllib.request.urlopen(source, timeout=30) as r:  # noqa: S310 - a fixed https address
            return json.loads(r.read().decode("utf-8"))
    with open(source, encoding="utf-8") as f:
        return json.load(f)


def _resolve(spec: dict[str, Any], node: Any, depth: int = 0) -> Any:
    if depth > 20:
        return node
    if isinstance(node, list):
        return [_resolve(spec, x, depth + 1) for x in node]
    if not isinstance(node, dict):
        return node
    ref = node.get("$ref")
    if isinstance(ref, str) and ref.startswith("#/"):
        target: Any = spec
        for part in ref[2:].split("/"):
            target = target.get(part, {}) if isinstance(target, dict) else {}
        return _resolve(spec, target, depth + 1)
    return {k: _resolve(spec, v, depth + 1) for k, v in node.items()}


def _split(operation_id: str) -> tuple[str, str]:
    m = re.match(r"^([a-z]+)([A-Z0-9].*)$", operation_id)
    if not m:
        raise ValueError(f"operationId {operation_id!r} does not start with a product name")
    return m.group(1), m.group(2)


def load_operations(source: str = DEFAULT_SPEC) -> tuple[dict[str, Any], list[Operation]]:
    spec = read_spec(source)
    ops: list[Operation] = []
    for path, methods in spec.get("paths", {}).items():
        for http_method, raw in methods.items():
            op = _resolve(spec, raw)
            product, method = _split(op["operationId"])
            if product not in PRODUCTS:
                raise ValueError(f"{op['operationId']}: product {product!r} is not in PRODUCTS; add it there")
            params = op.get("parameters", [])
            order = re.findall(r"\{(\w+)\}", path)
            path_params = sorted(
                (Param(p["name"], True, p.get("description", ""), p.get("schema", {})) for p in params if p.get("in") == "path"),
                key=lambda p: order.index(p.name),
            )
            query = [Param(p["name"], bool(p.get("required")), p.get("description", ""), p.get("schema", {})) for p in params if p.get("in") == "query"]
            idem = next((p for p in params if p.get("in") == "header" and p.get("name") == "Idempotency-Key"), None)
            body = op.get("requestBody")
            schema = body["content"]["application/json"].get("schema") if body else None
            required_fields = set((schema or {}).get("required", []))
            retry_safe = (
                http_method.upper() == "GET"
                or idem is not None
                or bool(required_fields & {"filingId", "batchId"})
            )
            ops.append(Operation(
                operation_id=op["operationId"],
                product=product,
                method_name=method,
                http_method=http_method.upper(),
                path=path,
                summary=op.get("summary", ""),
                description=op.get("description", ""),
                deprecated=bool(op.get("deprecated")),
                path_params=path_params,
                query_params=query,
                has_body=body is not None,
                body_required=bool(body and body.get("required")),
                body_schema=schema,
                idempotency="none" if idem is None else ("required" if idem.get("required") else "optional"),
                retry_safe=retry_safe,
                prices=list(op.get("x-taxstreem-price", []) or []),
            ))
    names = [(o.product, o.method_name) for o in ops]
    dupes = {n for n in names if names.count(n) > 1}
    if dupes:
        raise ValueError(f"two operations would share a method name: {sorted(dupes)}")
    product_order = list(PRODUCTS)
    ops.sort(key=lambda o: (product_order.index(o.product), o.path, o.http_method))
    return spec, ops


def camel(name: str) -> str:
    """job_id -> jobId, taxId -> taxId, ValidateRc -> validateRc."""
    parts = re.split(r"[_\-\s]+", name)
    head = parts[0][:1].lower() + parts[0][1:]
    return head + "".join(p[:1].upper() + p[1:] for p in parts[1:])


def pascal(name: str) -> str:
    c = camel(name)
    return c[:1].upper() + c[1:]


def snake(name: str) -> str:
    """ValidateRc -> validate_rc, taxId -> tax_id, job_id -> job_id, CitComputeBatch -> cit_compute_batch."""
    s = re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", name)
    s = re.sub(r"([A-Z]+)([A-Z][a-z])", r"\1_\2", s)
    return re.sub(r"[-\s]+", "_", s).lower()


def one_line(text: str, limit: int = 0) -> str:
    t = re.sub(r"\s+", " ", text or "").strip()
    return t if not limit or len(t) <= limit else t[: limit - 1].rstrip() + "…"
