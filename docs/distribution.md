# H13 · Distribución

Cada versión se entrega como archivo comprimido con `gear`, README y licencia. La matriz de compilación cubre Linux, Windows y macOS en AMD64 y ARM64. El paquete de Windows es ZIP y los demás son tar.gz. `gear --version` identifica la versión compilada.

## Instalar

1. Descargá el paquete correspondiente y `checksums.txt` desde la versión publicada en [GitHub Releases](https://github.com/lucasjaviluna/your-gear-v2/releases). Elegí la arquitectura de tu equipo.
2. Verificá la procedencia del paquete con GitHub CLI usando `gh attestation verify ARCHIVO -R lucasjaviluna/your-gear-v2`. El checksum en `checksums.txt` permite detectar cambios en el archivo. Verificalo con `sha256sum` en Linux, `shasum -a 256` en macOS o `Get-FileHash -Algorithm SHA256 ARCHIVO` en PowerShell y compará el valor con el manifiesto.
3. Descomprimí el paquete en una carpeta privada. Copiá `gear` o `gear.exe` a una carpeta incluida en tu PATH. En Linux o macOS, si fuera necesario, habilitá ejecución con `chmod +x gear`.
4. Abrí una terminal nueva y ejecutá `gear --version` y `gear`. La versión requiere un entorno de terminal interactiva.

El manifiesto por sí solo no autentica los archivos. La atestación de GitHub identifica la procedencia de la compilación. No se publica una versión durante la apertura del PR.

## Actualizar y volver atrás

Cerrá Gear antes de reemplazar el ejecutable. Conservá una copia de la versión anterior y una copia del directorio de configuración completo mientras Gear está cerrado. Después descargá y verificá la nueva versión, reemplazá el ejecutable y comprobá `gear --version`. En Windows la aplicación debe estar cerrada para reemplazar el archivo en uso.

Para volver atrás, cerrá Gear y restaurá el ejecutable anterior. Si la versión nueva migró SQLite a un esquema que el binario anterior no admite, restaurá también la copia de configuración previa. Esto devuelve los datos al momento de la copia y descarta las sesiones o ajustes posteriores. La configuración se ubica en `os.UserConfigDir()` bajo `your-gear`. En Windows suele estar en `%AppData%`, en macOS en `~/Library/Application Support` y en Linux en `$XDG_CONFIG_HOME` o `~/.config`.

## Publicar una versión

El workflow `Release` se ejecuta al crear un tag `v*`. Ejecuta pruebas en Linux, Windows y macOS. Luego GoReleaser crea seis paquetes y `checksums.txt`, abre un release en borrador y GitHub Actions genera atestaciones. Revisá el borrador, los paquetes, las atestaciones y el CI antes de publicarlo. Un fallo de atestación deja el borrador para revisión. El tag y la publicación son acciones separadas.

En cada PR, CI crea un snapshot sin publicar y verifica el checksum, extrae el binario y ejecuta `--help` y `--version` en Linux AMD64, Windows AMD64 y macOS ARM64. La compilación cruzada incluye las seis combinaciones. La aceptación manual en cada plataforma y las verificaciones de instalación, actualización y rollback con un release real están pendientes.
