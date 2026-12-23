# H3 · Sesiones locales de YG2

## Persistencia

SQLite propia con `database/sql` y `modernc.org/sqlite` v1.58.0, sin YTK ni Engram como dependencias. El almacén usa el directorio devuelto por `os.UserConfigDir()`, bajo `your-gear/session-store/sessions.sqlite`. Migraciones numeradas hasta v4 con `PRAGMA user_version`, transacción, WAL y synchronous FULL. Esquema: sessions (identidad, workspace, estado, historial JSON, referencia externa opcional), turns (prompt y estado), events (secuencia y payload). Un lock del SO permite una sola instancia Gear por almacén; otra instancia recibe error explícito. La liberación tras caída permite identificar turnos interrumpidos.

La versión 3 agrega las columnas opcionales `workflow` y `benchmark` en `sessions`. El flujo activo se actualiza junto con el historial al completar un turno. La muestra calificada conserva métricas y veredicto sin copiar la tarea ni el plan. La migración se realiza al abrir el almacén. Los binarios que admiten hasta v2 rechazan bases v3. Ver [planificación y recuperación](planning.md).

La versión 4 agrega `events.metric`, una columna opcional para los [eventos de observabilidad](observability.md). Los turnos antiguos conservan su contenido original sin reconstruir métricas. Al volver a un binario que solo admite v3 hace falta restaurar una copia anterior compatible. Para conservarla, cerrá Gear y copiá el directorio del almacén antes de abrir la nueva versión.

Los permisos se solicitan como 0700 en directorio y 0600 en archivo; en Windows rigen ACL del usuario. No hay cifrado de aplicación ni redacción general de secretos en los mensajes: no pegar secretos y proteger el directorio. No se persisten credenciales del keyring ni tokens OAuth como parte del contrato. El scope es un hash de la identidad visible seleccionada (perfil/modalidad/modelo y cuenta cuando se informa); es filtro local, no frontera de seguridad entre usuarios. Los prompts y resultados pueden contener datos sensibles. La exportación de métricas es explícita. No hay sincronización ni backup automático.

## Durabilidad y recuperación

Antes de una solicitud se crea un turno running. El recorder confirma eventos (incluidos deltas) antes de publicarlos, y la decisión e intención de ejecutar antes de cualquier operación que usa PreparedTool. Si falla una escritura del journal, se detiene el loop; no se ejecuta una acción cuya intención no pudo confirmarse. ToolCompleted guarda resultado si se alcanza ese checkpoint. Una intención sin resultado exitoso es un posible efecto incierto: no es una transacción distribuida ni un rollback. Los fallos y cancelaciones quedan en review; si una caída deja running, la próxima apertura con lock exclusivo lo cambia a review e interrupted.

Solo se confirma historial del modelo cuando el turno completa. Los fragmentos y resultados parciales se conservan para inspección local, no se vuelven a enviar automáticamente. Después de revisar manualmente los efectos, el usuario escribe una nueva instrucción; no hay reanudación a mitad de un stream ni replay de tool calls. Las aprobaciones históricas nunca habilitan operaciones nuevas. Se reconstruye el contexto del host.

## TUI

- Abrir Gear, elegir mismo perfil/modelo y enviar `/sessions`: flechas y Enter restauran, Esc vuelve. `/resume ID` permite selección directa.
- `/new` inicia otra sesión, creada al primer prompt. Cambiar/desactivar workspace separa el historial; el anterior se mantiene local.
- `/session` inspecciona el último turno (incluye efectos inciertos y fragmentos acotados). `/review` registra aceptación explícita de revisión; no autoriza acciones ni reenvía un prompt.
- Al restaurar una sesión de proyecto, habilitar la raíz original con `/workspace RUTA`; shell queda desactivado. Si no existe la raíz, iniciar una sesión nueva en otra carpeta. No se restauran permisos automáticamente.
- `/session doctor` ejecuta quick_check. `/delete ID confirm` elimina una sesión y sus eventos, no revierte archivos ni garantiza borrado físico irrecuperable del disco.
- Límites iniciales: 200 sesiones, 4 MiB de historial confirmado y 32 MiB de payloads de journal por sesión; no se purga automáticamente. Crear otra sesión o eliminar una innecesaria al alcanzar límites. El registro de deltas es síncrono al motor; ver [mediciones locales](quality.md#h11--medición-del-journal) y repetir en H14. Las consultas de navegación usan timeout de 3 s y pueden bloquear brevemente la TUI.

## Aceptación manual

**Resultado de aceptación (2026-12-13): OK**, según confirmación del responsable del proyecto. Ver [registro de aceptación H0–H4](quality.md#registro-de-aceptación-h0h4). Los procedimientos se conservan para futuras regresiones; no se dispone de un desglose de resultados por entorno.

1. Abrir simulador, habilitar workspace de prueba, enviar `tool: write_file {"path":"demo.txt","content":"hola"}`, aprobar. Salir, reabrir Gear, elegir mismo perfil, seleccionar sesión. Verificar historial y que no se vuelve a ejecutar la escritura.
2. Confirmar que shell está desactivado y que un prompt no se envía hasta habilitar la raíz original. Cambiar de proyecto y verificar separación de sesiones.
3. Cancelar durante una aprobación y revisar el estado. Reabrir y verificar que no se creó el archivo. Simular interrupción mientras un comando controlado se ejecuta: revisar diagnóstico y efectos antes de `/review`. No repetir automáticamente.
4. Abrir otra instancia simultánea: comprobar error de almacén ocupado. Ejecutar `/session doctor` y eliminar una sesión de prueba.
5. Repetir con API key y plan elegibles y los tres sistemas. Registrar perfil/modelo, resultado y fallos sin secretos. Los tests automatizados no sustituyen estas pruebas reales.

YTK permanece opcional y externo. Desde H8, `external_id` registra la última sesión YTK cuyo guardado y cierre se confirmaron. Cada nota se etiqueta con el ID de la sesión de Gear. Desactivar YTK o borrar una sesión de Gear conserva las notas externas. Al reanudar, la conexión del workspace sigue siendo explícita. Ver [memoria del proyecto](memory.md).

## Cierre ordenado (H3)

Esc cancela el turno y mantiene abierta la TUI. Ctrl+C con turno activo solicita cancelación; un segundo Ctrl+C solicita salir incluso si el turno todavía se está cancelando. El cierre externo a la TUI espera al worker antes de liberar SQLite. Ctrl+B cancela antes de volver a perfiles. Las señales externas SIGINT y SIGTERM cancelan el contexto del proceso (en Windows, las señales que el SO entrega a Go; no equivale a capturar todos los cierres de consola).

El runtime expone una señal de finalización independiente de los eventos visuales: se libera después del último checkpoint y de la limpieza del worker. Tanto el modo directo como el menú de perfiles esperan esta señal, incluso si Bubble Tea termina y ya no consume eventos. Se usa un contexto independiente para registrar la cancelación y un límite de 10 s para esperar el cierre. SQLite y su lock se cierran solo después de confirmar que el motor terminó; si falla el checkpoint se devuelve un error explícito. Si se agota el plazo, se informa cierre no confirmado y se mantiene el lock hasta que el proceso termine; al reiniciar se recupera el último checkpoint y se inspecciona la sesión. No se promete rollback ni captura de SIGKILL, pérdida de energía o terminación forzada. Los comandos conservan las limitaciones de cancelación del sistema operativo descritas en [seguridad](tools-security.md).

Pruebas de regresión del cierre ordenado (aceptación manual OK reportada): cancelar una respuesta y una aprobación pendiente con Esc y Ctrl+C; volver a perfiles con Ctrl+B; cerrar mediante SIGINT/SIGTERM externo en un entorno de prueba; reabrir y verificar el estado y que no se repitieron efectos. Si el sistema termina el proceso sin permitir cleanup, comprobar recuperación de running a review.

## Recovery Center y Recovery Context

La pantalla de perfiles muestra el total de sesiones pendientes (sin detalles de otras identidades). Tras elegir el perfil/modelo/cuenta original, o al abrir directamente con --profile, el chat abre automáticamente Recovery Center si hay pendientes de esa identidad. F2 o /recovery lo vuelve a abrir; Esc vuelve al chat, sin bloquear una tarea nueva. /sessions incluye también sesiones disponibles y archivadas, con estado, proyecto, ID corto y extracto del último prompt. Los estados distinguen cancelación, interrupción inesperada, fallo, lista para continuar y archivada.

Enter abre un diagnóstico navegable. C confirma revisión y prepara la continuación, L abre en solo lectura (no envía prompts), A archiva o desarchiva sin borrar evidencia, Esc vuelve sin ejecutar. /review abre la misma revisión explícita. Si hay workspace, C prepara el comando local con su ruta original; Enter confirma la habilitación y prepara el prompt de continuación. Shell sigue apagado. La solicitud al modelo requiere otro Enter explícito. No se reanuda un stream o herramienta en curso.

El estado durable recovering conserva la decisión de continuar aun si se cierra Gear antes de enviar. RecoveryContext recupera objetivo inicial y hasta tres turnos incompletos posteriores al último turno confirmado, con motivo, checkpoint, operaciones, extractos de argumentos y resultados y respuesta parcial. Indica turnos omitidos; los extractos son acotados y no sustituyen la verificación de archivos. El JSON (máximo 64 KiB, rechazo explícito si excede) viaja como datos en el mensaje de usuario; la instrucción developer es fija y no incluye contenido del journal. Puede contener datos sensibles del proyecto, como el historial normal. Solo se transmite al enviar una nueva instrucción tras revisión y confirmación de workspace. No reutiliza aprobaciones ni reenvía llamadas estructuradas parciales. La evidencia se incorpora al historial confirmado cuando la continuación completa; una nueva interrupción conserva el objetivo inicial y los últimos intentos. El modelo debe verificar el estado actual antes de cambios y cada efecto requiere nueva aprobación. No se garantiza que un LLM interprete siempre correctamente la evidencia ni que un resultado antiguo siga vigente.

Pruebas de regresión del Recovery Center (aceptación manual OK reportada): interrumpir una tarea, abrir YG2, verificar aviso inicial y selector automático en identidad correcta; Esc e iniciar otro trabajo; seleccionar, inspeccionar, abrir solo lectura, archivar/desarchivar, confirmar revisión, confirmar workspace y enviar la continuación. Verificar que no se envía nada antes del último paso y que no se restauran permisos.
