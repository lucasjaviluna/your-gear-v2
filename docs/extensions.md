# H9 · Servidores MCP y skills

Las extensiones están apagadas al abrir un chat. Habilitá primero el proyecto con `/workspace RUTA`. Con `/mcp` y `/skills` podés consultar las definiciones locales. La integración de [YTK](memory.md) se controla por separado.

## Prueba con el simulador

El [servidor de ejemplo](../examples/mcp-rules/main.go) responde con reglas ficticias guardadas en memoria. Usá una carpeta de binarios fuera del workspace. Desde la raíz del repositorio, en Linux o macOS:

```sh
go build -o "$HOME/gear-rules" ./examples/mcp-rules
go run ./cmd/gear
```

En Windows con PowerShell:

```powershell
go build -o "$HOME\gear-rules.exe" ./examples/mcp-rules
go run ./cmd/gear
```

Elegí el simulador y escribí `/workspace`. Reemplazá la ruta por la real de tu binario. En Windows también podés usar barras normales dentro de JSON, por ejemplo `C:/Users/Lucas/gear-rules.exe`.

```text
/mcp add demo {"command":"/home/lucas/gear-rules","tools":["lookup"]}
/mcp doctor demo
/mcp on demo
/mcp tools
tool: mcp_demo_lookup {"input":"{\"topic\":\"carrito\"}"}
```

Confirmá el diagnóstico y la activación por separado con **Ctrl+Y**. La llamada del último renglón abre una nueva aprobación. Primero rechazala con **Ctrl+N**. Repetila y aprobala para ver la regla del carrito vacío. El simulador sirve para comprobar los permisos y la comunicación por stdio sin usar cuota. Con un modelo que admita herramientas, también podés pedir «Consultá la regla del carrito vacío con la herramienta de demo».

## Configuración y permisos MCP

| Comando | Efecto |
| --- | --- |
| `/mcp list` | Muestra el directorio, los alias registrados y los activos. |
| `/mcp add ALIAS JSON` | Crea un archivo nuevo de configuración. No arranca procesos ni sobrescribe definiciones. |
| `/mcp doctor ALIAS` | Tras la confirmación, inicia el servidor y consulta el catálogo. Conserva el estado de activación anterior. |
| `/mcp on ALIAS` | Revisa ejecutable, hash y argumentos. Tras la confirmación, descubre y habilita las herramientas para el workspace del chat. |
| `/mcp tools` | Muestra los nombres efectivos y las descripciones de los servidores activos. |
| `/mcp off ALIAS` o `/mcp off` | Desactiva un servidor o todos sin borrar las definiciones. |

Cada definición está en `os.UserConfigDir()/your-gear/mcp/ALIAS.json`. El alias empieza con una letra minúscula y admite hasta 16 letras minúsculas, números o guiones. Editá el archivo local para actualizarlo y desactivá y reactivá el servidor para cargar los cambios. Gear ignora definiciones ejecutables del repositorio.

```json
{
  "command": "/opt/equipo/bin/catalogo",
  "args": ["--stdio"],
  "tools": ["buscar", "consultar"]
}
```

`command` es una ruta absoluta fuera del proyecto. `args` contiene hasta 32 argumentos. La lista opcional `tools` restringe el catálogo a nombres exactos. Si se omite, se consideran todas las herramientas compatibles. Cada servidor admite hasta ocho páginas de descubrimiento y 16 KiB combinados de descripción y esquema. Se permiten hasta 16 herramientas MCP activas en total. Los nombres de origen admiten letras ASCII, dígitos, guiones y guiones bajos, hasta 42 caracteres. Se publican como `mcp_ALIAS_NOMBRE`.

**Revisá el programa antes de aprobarlo.** El diagnóstico y el descubrimiento ya ejecutan código con los permisos del usuario. El servidor recibe un entorno mínimo y arranca en el directorio de su ejecutable. Gear no proporciona un sandbox. Evitá intérpretes con scripts que el proyecto pueda modificar. La huella SHA-256 protege la identidad del ejecutable revisado entre operaciones, pero no certifica su origen ni el de sus scripts, módulos o recursos. No guardes secretos en los argumentos ni en el archivo. Los argumentos y resultados de herramientas pueden formar parte de la conversación y de los checkpoints.

Cada operación abre una conexión local por stdio con el SDK oficial de Go y un plazo de 12 segundos. Al terminar, cierra la sesión y el proceso. La cancelación aplica la política de procesos de Gear. En Windows la terminación de descendientes no está garantizada. Este ciclo sirve para herramientas independientes. Los servidores que necesitan estado entre solicitudes, el transporte HTTP y la autenticación remota quedan fuera de H9.

Antes de cada llamada, el runtime valida el objeto contra el esquema del servidor y muestra el nombre, el proyecto, el ejecutable y los argumentos normalizados. El parámetro `input` es una cadena JSON para mantener una interfaz uniforme con proveedores de esquema estricto. Se aceptan esquemas de objeto de hasta 4 KiB compatibles con `jsonschema-go`, sin descargar referencias externas. Tras **Ctrl+Y** se verifica de nuevo el binario y se compara el nombre, el esquema y la descripción. Los resultados de texto o JSON tienen un límite de 12 KiB. Si se pierde la respuesta, verificá el estado externo antes de volver a autorizar una operación.

La aprobación de un plan no autoriza llamadas. Gear excluye MCP de consultas sin herramientas, análisis de solo lectura, especificación, verificación, diagnósticos del modelo, benchmarks y turnos con evidencia de recuperación. En un cambio directo o una implementación, cada llamada exige aprobación incluso si el servidor la declara de lectura. Al volver a conectar el proyecto, abrir otra sesión o volver a perfiles se descarta la activación.

## Skills

Cada skill es un archivo UTF-8 de hasta 4096 bytes con indicaciones en Markdown. Gear distingue `project/NOMBRE` en `.gear/skills/NOMBRE/SKILL.md` del proyecto y `user/NOMBRE` en `os.UserConfigDir()/your-gear/skills/NOMBRE/SKILL.md`. El nombre admite letras ASCII, dígitos, guiones y guiones bajos. No se resuelven enlaces simbólicos de la guía ni se ejecutan scripts.

Probá la [skill incluida](../.gear/skills/revision-go/SKILL.md) con este repositorio como workspace:

```text
/skills list
/skills show project/revision-go
/skills on project/revision-go
```

Revisá el origen, la ruta, la huella y el texto completo. Usá **Ctrl+Y** para habilitar una guía o **Esc** para descartarla. Con un perfil real pedí una revisión del cambio y después usá `/skills off`. El simulador omite el envío de la guía para evitar que el eco la copie al historial.

Solo hay una guía activa a la vez. Se valida de nuevo antes de cada turno elegible. Si cambia o desaparece, se desactiva. Se incorpora como contexto transitorio del usuario, sin ampliar los permisos y sin desplazar la solicitud obligatoria. Los benchmarks y la recuperación con evidencia se mantienen aislados. Un proveedor puede mencionar contenido de la skill en su respuesta.

## Aceptación manual

1. Probá el servidor de ejemplo y verificá que negar la llamada permita seguir chateando. Repetí con aprobación y comprobá el resultado.
2. Con el servidor activo, mové el ejecutable de prueba y comprobá que el intento falle de forma controlada. Restauralo y volvé a activar el servidor.
3. Revisá una skill, cambiala y verificá que Gear la desactive antes de usar el contenido nuevo.
4. Abrí otra sesión y confirmá que ninguna extensión herede las aprobaciones anteriores.
5. Con un perfil autorizado, registrá sistema operativo, modelo, resultado y consumo. No incluyas datos confidenciales en la evidencia.

Para repetir la prueba automatizada con un servidor local en un proceso separado, ejecutá `go test -count=1 ./internal/extensions ./internal/tui ./internal/agent`. La prueba de MCP usa el propio binario de tests, sin servidores de terceros ni facturación.
