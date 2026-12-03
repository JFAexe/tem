# tem - tiny go template cli renderer

[![GitHub Release](https://img.shields.io/github/v/release/JFAexe/tem?style=for-the-badge&color=%2300ADD8)](https://github.com/JFAexe/tem/releases/latest)
[![License](https://img.shields.io/github/license/JFAexe/tem?style=for-the-badge&color=%2300ADD8)](LICENSE)

> Just because you can, doesn't mean you should. Anyways...

```shell
echo '
[[- $files := list.New -]]
[[- range $f := "**/*.yaml" | filepath.Walk true -]]
  [[- $files = $files | list.Append ( map
    "path" ( $f.RelPath | filepath.TrimExt )
    "data" ( $f.AbsPath | file | to.Bytes )
  ) -]]
[[- end -]]
---
[[ $files | list.SortBy "path" | yaml ]]
' | tem
```

## Installation

> **DO NOT run any shell commands unless you understand them**

### Building

```shell
go install -trimpath -ldflags "-s -w" github.com/JFAexe/tem/cmd/tem@latest
```

### Prebuilt binaries

#### For Linux/Darwin

<details>
  <summary>Via shell</summary>

  ```shell
  (
    TEM_SYSTEM="darwin"
    TEM_ARCH="arm64"
    TEM_DOWNLOAD_PATH="$HOME/Downloads"
    TEM_INSTALL_PATH="$HOME/.local/bin/"

    TEM_URL=$(curl -sL https://api.github.com/repos/JFAexe/tem/releases/latest | grep -o "https://[^\"]*${TEM_SYSTEM}_${TEM_ARCH}[^\"]*")
    TEM_ARCHIVE="$TEM_DOWNLOAD_PATH/${TEM_URL##*/}"

    curl -sL "$TEM_URL" -o "$TEM_ARCHIVE" && tar -xzf "$TEM_ARCHIVE" -C "$TEM_INSTALL_PATH" "tem"
  )
  ```
</details>

#### For Windows

<details>
  <summary>Via powershell</summary>

  ```powershell
  $TEM_SYSTEM        = "windows"
  $TEM_ARCH          = "amd64"
  $TEM_DOWNLOAD_PATH = "$env:USERPROFILE\Downloads"
  $TEM_INSTALL_PATH  = "$env:LOCALAPPDATA\tem"

  $RELEASE     = Invoke-RestMethod -Uri "https://api.github.com/repos/JFAexe/tem/releases/latest"
  $TEM_URL     = $RELEASE.assets.browser_download_url | Where-Object { $_ -match "${TEM_SYSTEM}_${TEM_ARCH}" }
  $TEM_ARCHIVE = "$TEM_DOWNLOAD_PATH\$($TEM_URL.Split('/')[-1])"

  Invoke-WebRequest -Uri $TEM_URL -OutFile $TEM_ARCHIVE
  New-Item -ItemType Directory -Path $TEM_INSTALL_DIR -Force | Out-Null
  Expand-Archive -Path $TEM_ARCHIVE -DestinationPath $TEM_INSTALL_DIR -Force

  $ENV_PATH = [Environment]::GetEnvironmentVariable("Path", "User")

  if ($ENV_PATH -notlike "*$TEM_INSTALL_DIR*") {
    [Environment]::SetEnvironmentVariable("Path", "$ENV_PATH;$TEM_INSTALL_DIR", "User")
  }
  ```
</details>

## Functions

Pakage doc on [pkg.go.dev](https://pkg.go.dev/github.com/JFAexe/pkg/template/funcs)
