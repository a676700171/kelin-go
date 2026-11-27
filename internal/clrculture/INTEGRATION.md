# CLR zh-CN compatibility library

This package adapts the source-only offline implementation in tools/nlscompat.
All library source here is available under LGPL-2.1-or-later; retain the
upstream notices and LICENSE.wine. This does not relicense application code.

The original upstream attribution, source identity and modification history
are in NOTICE.wine.md. Additional modifications: a pure Go runtime facade,
explicit immutable resource loading, CLR prefix/string-reference handling,
and search consumption-boundary corrections verified against original APIs.

Range and suffix additions are checked against 471111 original Framework
EndsWith states and 2930715 IndexOf(string,startIndex) states. The facade retains
UTF-16 argument/receiver precedence, original receiver empty checks, zero-count
search semantics, compression boundaries and suffix-specific NUL/ignorable
handling. No ordinal or reverse-string substitute is used. This is still the
recorded zh-CN NLS profile, not every deployment's culture/version.

Source distribution and relinking:

- Keep this entire directory, the complete application source, go.mod/go.sum
  and build scripts available with any combined binary distribution.
- Users may modify this library and rebuild/relink the application using
  `go build ./cmd/server`, or `scripts/build-linux.ps1` for CGO-disabled Linux.
- Do not impose restrictions on library modification, relinking or reverse
  engineering for debugging those modifications. No warranty is provided.
- A binary-only delivery is not covered by this source-delivery workflow;
  complete the applicable LGPL distribution requirements before publishing.

Data is separate from library code. No Windows NLS file is embedded, copied
to this directory or included in deployment/source archives. LoadFile accepts
only the privately observed SHA256/version/GUID profile. A deployment must
explicitly provide that resource and independently have the right to use it;
there is no download, arbitrary system-file discovery or silent substitution.

This proves the recorded .NET Framework zh-CN profile, not the culture/version
of an unobserved old IIS deployment or SQL Server collation. It does not
implement IgnoreCase, arbitrary CompareOptions or arbitrary NLS versions.
