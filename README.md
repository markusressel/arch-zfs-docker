<h1 align="center">
  <img src="docs/assets/icon.svg" width="144" height="144" alt="arch-zfs-builder icon">
  <br>
  arch-zfs-builder
  <br>
</h1>

<h4 align="center">ZFS packages for every new Arch Linux kernel, built on your own server.</h4>

<div align="center">

[![Programming Language](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)]()
[![Web UI](https://img.shields.io/badge/Vue-4FC08D?logo=vuedotjs&logoColor=white)]()
[![Tests](https://github.com/markusressel/arch-zfs-builder/actions/workflows/test.yml/badge.svg)](https://github.com/markusressel/arch-zfs-builder/actions/workflows/test.yml)
[![Documentation](https://img.shields.io/badge/docs-online-1793d1)](https://markusressel.github.io/arch-zfs-builder/)
[![License](https://img.shields.io/badge/license-AGPLv3-blue.svg)](/LICENSE)

</div>

<p align="center">
  <a href="https://markusressel.github.io/arch-zfs-builder/"><b>Documentation</b></a> ·
  <a href="https://markusressel.github.io/arch-zfs-builder/demo/"><b>Demo of the web UI</b></a>
</p>

<p align="center"><img src="docs/screenshots/dashboard.png" width="90%" alt="Dashboard: upstream sync state and package catalog"></p>

Builds `zfs-linux` and `zfs-utils` packages for the Arch Linux kernels (`linux`, `linux-lts`) as soon as Arch Linux
publishes a new kernel, and serves them as a pacman repository. It runs in Kubernetes, or on one machine with Docker,
and has a web UI for the kernels, the builds and their logs.

## Features

* [x] Builds `zfs-linux` and `zfs-utils` as soon as Arch Linux publishes a new `linux` or `linux-lts`
* [x] Serves them as a pacman repository, optionally signed
* [x] Knows which kernels OpenZFS supports, warns before a build that will probably fail
* [x] Rebuilds the module when it no longer matches the OpenZFS version of `zfs-utils`
* [x] Runs builds as Kubernetes Jobs, or as Docker containers on a single machine
* [x] Web UI
    * [x] Dashboard with the kernels of Arch Linux next to the packages of the repository, grouped per kernel and
      OpenZFS release as clients install them
    * [x] Install page with the `pacman.conf` section for each kernel
    * [x] Builds of any kernel and OpenZFS version, with highlighted, searchable build logs and a build history
      that outlives the jobs
    * [x] Analytics: failing kernels, success rates and their trends, build durations, filterable charts
* [x] Prometheus metrics

<details>
<summary>More screenshots</summary>

**Install:** pacman setup with copyable snippets for the chosen kernel.

![Install page with the pacman.conf section and the install command](docs/screenshots/install.png)

**Builds:** build any kernel and OpenZFS version, follow running jobs and open their logs.

![Builds page with the build form and the job history](docs/screenshots/builds.png)

**Analytics:** what needs attention, health per kernel, build durations and a filterable list of builds.

![Analytics page: health per kernel, the last 30 days with trends, build durations and the list of builds](docs/screenshots/analytics.png)

</details>

## Quick start

Deploy the server in Kubernetes with the manifests in [`deploy/k8s/`](deploy/k8s/), see
[Deploy in Kubernetes](https://markusressel.github.io/arch-zfs-builder/getting-started/kubernetes/). Then add the
repository on each client:

```ini
[zfslocal]
SigLevel = Optional TrustAll
Server = https://zfs.example.com/$repo/$arch
```

```bash
sudo pacman -Syu zfs-linux zfs-utils
```

When the repository has no package for the newest kernel yet, a full upgrade fails on the kernel dependency of
`zfs-linux`. [Updating while ZFS is held back](https://markusressel.github.io/arch-zfs-builder/guides/held-back-updates/)
has the command for that case.

## Development

```bash
just install-ui && just build-ui   # once: the server embeds the web UI
just dev                           # server with builds in local Docker, UI with hot reload on :5173
go test ./... && just test-ui
just docs-serve                    # this documentation on http://localhost:8001
```

See [Development](https://markusressel.github.io/arch-zfs-builder/development/).

## Acknowledgements

This project started as a fork of [jbrodriguez/arch-zfs-docker](https://github.com/jbrodriguez/arch-zfs-docker) by
Juan B. Rodriguez, a Docker image that builds `zfs-linux-lts` and `zfs-utils`. It has since grown into its own
project and is no longer connected to that fork.

## License

```text
arch-zfs-builder
Copyright (C) 2024  Markus Ressel

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
```
