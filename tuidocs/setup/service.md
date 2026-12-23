---
title: Step 2, Service
order: 2
keywords: [service, base url, root address, reuse, new service, name]
screens: [setup/service]
---
# Step 2, Service

A **service** is one instance of a system, for example the Nextcloud that runs on your NAS: the provider plus the root address it is reached at. Several connections can share one service.

- `service` lists the services you already have for this provider, and `(new service)` at the end. Use {left} and {right} or {enter} to choose. If you have one, it is the first row and already chosen, so {save} without a choice reuses it.
- With a service you have, the step says that it is reused unchanged. Nothing about it changes, and the rows below stay hidden.
- With `(new service)`, two more rows appear:
  - `name`: a short name you choose, without spaces, such as `nas`. Other places refer to the service by it.
  - `base url`: the root address of the instance, with http or https and without /api, such as `https://nas.local`. If the provider has a usual address, it is filled in.
  - A provider with server addresses adds, for each one, the server name, `port` and, where there is a choice, `encryption`. Type the name and port as your provider states them, never a whole address with `://`. A provider without a base url does not show that row.

{save} checks the step and goes on to step 3. A name that exists already is refused, with the hint to choose that service in the first row instead. {back} returns to step 1.

Nothing is saved yet. The new service is written together with everything else in step 6.

More on this: `qconnect help configuration`.
