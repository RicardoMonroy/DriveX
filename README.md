# DriveX

Tus nubes como carpetas en Linux. DriveX monta Google Drive, OneDrive, Box,
Dropbox y pCloud bajo demanda usando [rclone](https://rclone.org): los archivos
se descargan cuando los abres y puedes liberar espacio cuando quieras.

![DriveX](docs/screenshot.png)

## Funciones

- Asistente para agregar nubes: inicias sesión en tu navegador y listo.
- Montaje bajo demanda en `~/Nubes/<nombre>`, con límite de caché por nube.
- «Liberar espacio» y «Desmontar» protegidos: no se ejecutan con subidas pendientes.
- Cuota (usado, libre, papelera) y límites de cada proveedor.
- «Reconectar» cuando una sesión vence.
- Ícono en la bandeja (Waybar, KDE, GNOME con AppIndicator) e inicio con la sesión.

## Instalar

Descarga el paquete de la [última versión](https://github.com/RicardoMonroy/DriveX/releases/latest):

```bash
# Debian / Ubuntu
sudo apt install ./drivex_*_amd64.deb
# Fedora
sudo dnf install ./drivex-*.x86_64.rpm
# Arch (AUR)
yay -S drivex-bin
```

En Debian y Ubuntu el rclone de los repositorios es muy antiguo (1.60);
DriveX descarga automáticamente el rclone oficial (versión fija y con checksum
verificado) en `~/.local/share/drivex/bin/`.

## Requisitos

- `rclone`, `fuse3`, `webkit2gtk-4.1`
- Para compilar: Go 1.26+, Node.js y el CLI de [Wails v2](https://wails.io)

## Compilar y empaquetar

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
./scripts/build.sh
./build/bin/DriveX
# paquetes .deb, .rpm y tarball para el AUR en dist/ (requiere nfpm)
./scripts/package.sh 0.1.0
```

### Client ID de Google Drive

Google requiere un client_id propio para Drive. Para que quienes usen tu
compilación no tengan que crear uno, copia `drive-client.env.example` a
`drive-client.env` (no se sube a git) con el cliente «App de escritorio» de tu
proyecto de Google Cloud. `scripts/build.sh` lo incluye en el binario.

## Cómo funciona

- `rclone rcd` corre como servicio de systemd del usuario (`drivex-rcd.service`)
  en un socket Unix privado, así los montajes siguen activos aunque cierres la
  ventana.
- Configuración en `~/.config/drivex`, caché en `~/.cache/drivex`, credenciales
  en el `rclone.conf` de siempre.

## Privacidad

DriveX corre por completo en tu equipo y no envía datos a nadie más que a tu
proveedor de nube. Ver la [política de privacidad](https://ricardomonroy.github.io/DriveX/privacidad.html).

## Licencia

[GPL-3.0](LICENSE) o posterior.
