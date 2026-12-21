Prefer to use Pull Requests to add multiple features/fixes.

Versioning is manual: releases are cut by pushing a `v*` tag
(`git tag -a v1.4.0 -m v1.4.0 && git push origin v1.4.0`), which triggers the
`build` workflow to compile every platform and publish the GitHub Release. The
workflow then writes the tag into `version.go` (commit `chore: version vX.Y.Z` on
`main`); never edit that value by hand and never bump or push tags
automatically. Commit messages follow Conventional Commits (`feat:`, `fix:`,
`type!:`, ...) so the history justifies the bump.


___

Prefer to use builtin tools inside the program project, example: do not use the Windows ping command, create repo own golang ping (or use some go lib in some cases)...
___

