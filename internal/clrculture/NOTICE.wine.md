# CLR NLS compatibility source attribution

`table.go` and `key.go` adapt NLS layout and weight-processing logic from
Wine's `dlls/kernelbase/locale.c`, under LGPL-2.1-or-later. They are not linked
into the original offline tool. This source-only runtime adaptation is
integrated through the explicit Engine API; see INTEGRATION.md for its
resource, validation, source-delivery and relinking boundaries.

Upstream: https://github.com/wine-mirror/wine/blob/master/dlls/kernelbase/locale.c

Inspected source SHA256:
`76584B5426836B1B0C8600EFCED75F780046F48BBC23A609D0C76C873954EC77`

Original copyright notices:

- Copyright 1995 Martin von Loewis
- Copyright 1998 David Lee Lambert
- Copyright 2000 Julio César Gázquez
- Copyright 2003 Jon Griffiths
- Copyright 2005 Dmitry Timoshkov
- Copyright 2002, 2019 Alexandre Julliard

This library is free software; you can redistribute it and/or modify it under
the terms of the GNU Lesser General Public License as published by the Free
Software Foundation; either version 2.1 of the License, or (at your option)
any later version. It is distributed without any warranty; see `LICENSE.wine`.

Modifications: bounds-checked Go parser for the explicitly observed zh-CN NLS
profile, Go slices/maps, explicit rejection of unsupported table layouts,
and an offline CLR sort-key differential runner. Two observed Windows behaviors
were added beyond the inspected Wine source: supplementary variation-selector
pair removal, and repeat-mark secondary weights after non-kana characters.
The original source was exploratory tooling. This runtime copy additionally
implements the independently observed prefix and substring boundaries.
Retain complete library source and the distribution/relinking instructions;
this notice does not relicense the rest of the project.

The original Windows NLS file stays in the private analysis directory and is
not included in the source package. It was selected only after the challenge
oracle's own process reported it as an active mapped sorting resource.
