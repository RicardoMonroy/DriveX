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

Los paquetes están en la página de [versiones](https://github.com/RicardoMonroy/DriveX/releases/latest).
Solo para x86_64. Todos instalan DriveX en el lanzador de aplicaciones.

### Debian / Ubuntu (Debian 12+, Ubuntu 22.04+)

Descarga `drivex_<versión>_amd64.deb` y ejecuta:

```bash
sudo apt install ./drivex_0.1.1_amd64.deb
```

El rclone de los repositorios de Debian y Ubuntu es muy antiguo (1.60). La
primera vez que abras DriveX descargará el rclone oficial (versión fija y con
checksum verificado) en `~/.local/share/drivex/bin/`. No tienes que instalar
rclone tú.

### Fedora

Descarga `drivex-<versión>-1.x86_64.rpm` y ejecuta:

```bash
sudo dnf install ./drivex-0.1.1-1.x86_64.rpm
```

### Arch Linux y derivadas (Omarchy, EndeavourOS, Manjaro…)

El paquete `drivex-bin` todavía no está en el AUR (el registro de cuentas del
AUR está pausado). Mientras tanto, instálalo con el `PKGBUILD` del repositorio:

```bash
git clone https://github.com/RicardoMonroy/DriveX.git
cd DriveX/packaging/aur
makepkg -si
```

`makepkg` descarga el binario de la versión publicada, comprueba su checksum e
instala las dependencias (`rclone`, `fuse3`, `webkit2gtk-4.1`, `gtk3`).

### Primer uso

1. Abre **DriveX** desde tu lanzador de aplicaciones.
2. Da clic en **Agregar nube**, elige tu proveedor e inicia sesión en el navegador.
3. Tu nube aparece en `~/Nubes/<nombre>`.

Con Google Drive verás el aviso «Google no ha verificado esta app»: elige
**Avanzado → Ir a DriveX**. Las cuentas de trabajo o escuela de Microsoft pueden
requerir la aprobación de su administrador.

Al cerrar la ventana, DriveX sigue en la bandeja del sistema. Para salir, usa
**Salir** en el menú de su ícono. Tus nubes siguen montadas aunque salgas.

### Desinstalar

Primero desmonta tus nubes desde DriveX y sal desde la bandeja. Luego:

```bash
systemctl --user disable --now drivex-rcd.service
rm -f ~/.config/systemd/user/drivex-rcd.service ~/.config/autostart/drivex.desktop
```

Y quita el paquete con `sudo apt remove drivex`, `sudo dnf remove drivex` o
`sudo pacman -R drivex-bin`.

Para borrar también la configuración y la caché: `rm -rf ~/.config/drivex ~/.cache/drivex ~/.local/share/drivex`.
Tus credenciales siguen en `~/.config/rclone/rclone.conf`; bórralas con
`rclone config delete <nombre>`.

## Compilar desde el código

Requisitos: Go 1.26+, Node.js, el CLI de [Wails v2](https://wails.io),
`webkit2gtk-4.1`, `fuse3` y, para empaquetar, [nfpm](https://nfpm.goreleaser.com).

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
./scripts/build.sh
./build/bin/DriveX
# paquetes .deb, .rpm y tarball para el AUR en dist/
./scripts/package.sh 0.1.1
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
