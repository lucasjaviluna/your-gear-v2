# H2 · Tools y seguridad

## Capacidades

| Herramienta | Argumentos (strings) | Permiso |
|---|---|---|
| read_file | path | workspace habilitado |
| list_files | path | workspace habilitado |
| search_files | path, query | workspace habilitado |
| write_file | path, content | diff y aprobación por llamada |
| edit_file | path, old, new | coincidencia exacta única, diff y aprobación |
| run_command | program, args_json (array JSON de strings) | shell explícito y aprobación por llamada |

Todas las rutas de archivos son relativas, con separador /; "." significa raíz para directorios. Se rechazan rutas absolutas, traversal, symlinks observados, dispositivos de Windows, streams alternativos, archivos especiales y nombres sensibles frecuentes (.git, .env, claves, etc.). El usuario habilita la raíz desde la TUI; no se activa por instrucciones del modelo. `os.Root` limita operaciones directas de archivos a la raíz y se comprueba la identidad de ésta. Listado y búsqueda no siguen symlinks. Búsqueda literal sensible a mayúsculas, sin regex. Los archivos deben ser texto UTF-8, sin NUL, y de hasta 12 KiB. Directorios padres deben existir.

## Cambios y aprobación

El motor valida la tanda completa antes de ejecutar. Cada mutación prepara un snapshot y un diff con líneas escapadas, incluido el salto de línea. Solo Ctrl+Y permite ejecutar esa preparación; Ctrl+N devuelve un resultado de rechazo y no modifica el archivo. El gate usa un canal de decisión de una sola vez y respeta la cancelación. La escritura comprueba nuevamente identidad, contenido y modo, crea un temporal exclusivo en la misma carpeta y lo renombra sobre el destino. Conserva permisos básicos, no garantiza conservación de ACLs u otros metadatos. No hay borrado ni edición masiva implícitos.

El control de snapshot detecta cambios antes de la última comprobación, pero no es una transacción frente a otros procesos que modifican simultáneamente el destino. El rename no tiene las mismas garantías de atomicidad en todos los sistemas (especialmente Windows). No se promete protección frente a un atacante local que manipula el sistema de archivos concurrentemente, hardlinks, montajes o todos los alias del sistema de archivos. La lista de nombres sensibles no es un sistema DLP; no habilites un workspace con secretos que no deban enviarse al proveedor.

## Comandos

Desactivados por defecto. `/shell on` habilita el esquema; cada comando requiere aprobación explícita del ejecutable resuelto y todos sus argumentos. Se ejecuta directamente (sin interpolación automática de shell) desde el workspace, con un entorno de variables reducido, timeout de 30 segundos, salida acotada y código de salida. Si el usuario aprueba un intérprete o un programa que realiza IO, éste puede hacer operaciones fuera del workspace, acceder a credenciales del usuario en disco o usar la red: **no hay sandbox del sistema operativo**. Linux/macOS cancelan el grupo de procesos cuando reciben cancelación; Windows cancela el proceso directo. Descendientes que se separan del grupo, y descendientes en Windows, pueden sobrevivir. No hay garantía de rollback. El aislamiento fuerte y la contención integral de procesos quedan como mejoras explícitas, no como seguridad implementada.

## Límites y recuperación

- Archivos de hasta 12 KiB; resultados de 12 KiB, truncamiento indicado.
- Listado/búsqueda: hasta 1.000 entradas; búsqueda hasta 16 niveles.
- Argumentos de llamada de hasta 16 KiB, diff de hasta 64 KiB; comandos hasta 64 argumentos y 30 segundos.
- Turno de workspace: 12 rondas, 10 llamadas, 5 minutos y límites de tokens/texto de H1. Los tokens se evalúan después de reportarlos, no limitan facturación previa.
- No hay reintento automático ni Ctrl+R para turnos de workspace. Si hubo efectos y luego falla el turno, verificar el proyecto antes de reenviar. H3 incorpora persistencia/checkpoints; cancelar no revierte cambios aprobados.
- El contexto se descarta al cambiar o desactivar el workspace; los resultados ya enviados a un modelo no pueden recuperarse.

## Aceptación manual

Usar una carpeta de prueba con archivos no sensibles. Desde la TUI:

1. Sin workspace, pedir una lectura; no debe haber llamadas de archivos.
2. Enviar `/workspace RUTA`, verificar raíz, leer/listar/buscar. En simulador, usar `tool: read_file {"path":"demo.txt"}` y `tool: search_files {"path":".","query":"hello"}`.
3. Proponer creación `tool: write_file {"path":"new.txt","content":"hello"}`; revisar diff y rechazar. Verificar ausencia del archivo. Repetir y aprobar. Editar con `tool: edit_file {"path":"new.txt","old":"hello","new":"world"}`.
4. Intentar leer fuera de la raíz y seguir un symlink. Debe rechazarse. Cambiar el archivo desde otra terminal mientras el diff está pendiente; al aprobar debe fallar sin sobrescribir.
5. Activar shell y probar un comando inocuo (por ejemplo git --version; `tool: run_command {"program":"git","args_json":"[\\"--version\\"]"}`). Rechazar y aprobar por separado. Verificar cancelación y timeout con un proceso de prueba controlado.
6. Desactivar shell y workspace. Confirmar que el modelo no conserva el historial de archivos para el siguiente turno.
7. Repetir en Windows, Linux y macOS y con perfil API key y plan ChatGPT autorizados. Registrar modelo, modalidad, errores y resultados; no incluir secretos.

Tests unitarios y de integración agregados; CI de main #35 verde. **Resultado de aceptación (2026-12-13): OK**, según confirmación del responsable del proyecto. Ver [registro de aceptación H0–H4](quality.md#registro-de-aceptación-h0h4). Los procedimientos se conservan para futuras regresiones; no se dispone de un desglose de resultados por entorno.

## Contexto para seleccionar comandos

Cada turno ordinario de workspace comunica al modelo el SO, arquitectura, raíz lógica (cwd de comandos), formato de rutas, capacidades actuales y recomendaciones de sintaxis. Con shell habilitado, se añade un inventario acotado de nombres detectados por `exec.LookPath` (sin ejecutar programas; wrappers .cmd/.bat identificados en Windows). Con shell deshabilitado no se realiza ese inventario. No se transmiten las rutas absolutas, valores de variables, PATH, usuario ni hostname en este contexto. El inventario no garantiza ejecución exitosa, no es una lista de autorización y no habilita permisos. El contexto se antepone a cada ronda y no se conserva en el historial. Las herramientas/resultados pueden revelar información adicional según el uso autorizado.

## H9 · Procesos y herramientas MCP

El descubrimiento inicia un proceso con los permisos del usuario y requiere una revisión independiente. La definición se lee del directorio del usuario. El comando es absoluto, se comprueba su SHA-256 y se arranca sin shell implícito con un entorno reducido. Los argumentos pueden referenciar scripts u otros recursos que quedan fuera de esa huella. Revisá su procedencia antes de confirmar.

Las herramientas se registran con espacio de nombres y solo en turnos de workspace que permiten efectos. La preparación valida el JSON y la aprobación corresponde a la carga normalizada que se enviará. El servidor se vuelve a identificar antes de invocarlo. La descripción, el esquema y la salida son datos de terceros. Si la conexión se corta después de enviar una operación, puede haber efectos externos sin confirmar. Revisalos antes de intentar de nuevo. Ver [límites de MCP y skills](extensions.md).

## H10 · Subagentes

La delegación se inicia desde la TUI. El motor intersecta las herramientas disponibles con `read_file`, `list_files` y `search_files`, excluyendo las que requieren preparación y aprobación. Cada hijo valida las llamadas con su propio registro. El aislamiento separa historiales y permisos dentro del proceso. El contenido del workspace y los informes pueden contener datos sensibles. Revisá el alcance antes de [delegar](subagents.md).
