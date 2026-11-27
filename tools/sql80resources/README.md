# Saved SQL80 resources

`OriginalBundle()` lazily loads the byte-exact saved scalar resource embedded
from `assets/original-scalar-bundle.json`. It uses no runtime file paths,
environment variables, PE loading, or database access. Successful and failed
loading results are cached; the validated resource is immutable.

SHA256: `AB7E51629523F5234B40EF0D606B5A07F831A3285FA9FA6060F0E221B107858E`

Saved profile: CID `D024`, LCID `0804`, flags `08030001`, version `0`.

This is a saved resource identity, not proof of a new live SQL caller, complete
input domain, native initialization, storage behavior, or production rollout.
Callers must establish their own storage/profile acceptance before selecting
the resource. The public forum queries currently continue to pass a nil bundle.

The embedded-resource tests only check bytes, loader validation, cached sharing,
and tamper rejection. They do not invoke the original scalar/comparator. The
separate opt-in observation suites must not be enabled merely to check packaging.
