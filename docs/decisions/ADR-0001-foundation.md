# ADR-0001: Foundation choices

Status: accepted

The blueprint leaves several choices open ("Chi or Gin", "or an equivalent").

| Area | Choice | Reason |
| --- | --- | --- |
| Router | chi | Plain `net/http` handlers, so middleware and tests need no framework types |
| Database access | pgx and sqlc | Required by the blueprint. Generated code is committed and CI checks it is current |
| Migrations | goose, embedded in the binary | One image migrates SaaS and dedicated deployments alike |
| JavaScript workspace | pnpm workspaces, no task runner | Five apps and four packages do not need a build cache yet |
| API types | openapi-typescript and openapi-fetch | Types only, no generated runtime |
| Go layout | Packages are created when a phase needs them | Empty packages for twenty future modules say nothing |

The two Next.js staff applications stay separate, as in 12.1: a reception desk
never needs the admin bundle, and they can be deployed to different networks.
