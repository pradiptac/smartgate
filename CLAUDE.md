# Project rules

- **Keep [API.md](API.md) and [FEATURES.md](FEATURES.md) up to date, always.** Update them in the same commit as the change.
  - `API.md` is written by `pnpm generate` from `backend/api/openapi.yaml` and the errors in the backend. Never change it by
    hand.
  - `FEATURES.md` is written by hand, for people who do not program. Change it whenever the product does something new,
    different or no longer. It names only what is built.
- Tick the [checklist](docs/product/implementation-checklist.md) and correct the
  [known limitations](docs/product/known-limitations.md) with it.
- What the product should become is in the [blueprint](docs/product/blueprint.md), and why it is built this way in
  [docs/decisions](docs/decisions). How to run and test it is in the [README](README.md).
