# H11 · Observabilidad local

Después de un turno, escribí `/metrics` en el chat. Podés usar estos comandos con clasificación automática activa, durante la revisión de una sesión o después de volver con `/resume`. Gear los resuelve localmente sin consultar al modelo ni cambiar el historial de la conversación.

| Comando | Qué muestra o crea |
| --- | --- |
| `/metrics` | Modelo activo, resumen de la sesión y hasta diez turnos recientes con sus referencias de tarea. |
| `/metrics trace` | Cronología de la última tarea medida, con sus etapas en orden de ejecución. |
| `/metrics trace ID` | Detalle de una tarea identificada por los 16 caracteres de la referencia que muestra el resumen. |
| `/metrics export` | Vista previa del alcance y de los datos incluidos. |
| `/metrics export confirm` | Un archivo JSON nuevo en el directorio de configuración del usuario, bajo `your-gear/exports`. La TUI muestra la ruta completa. |

El informe abarca los últimos **100 turnos de la sesión activa** para el perfil y modelo seleccionados. Si se supera ese límite, se indica el recorte. Una tarea que empezó antes de la ventana puede quedar incompleta. Los turnos anteriores a H11 se cuentan por separado sin inventar mediciones.

## Cómo leer una tarea

Una conversación ordinaria, una ejecución directa y una delegación reciben una referencia propia por turno. En SDD, la especificación, la implementación y la verificación comparten una referencia incluso después de editar y reabrir el plan. La referencia se genera independientemente del texto. Las etapas con un plan ya aprobado o editado indican su revisión.

- **Tiempo medido** suma la duración de los turnos con evento final y la clasificación aceptada, si la hubo. Incluye la espera de aprobaciones durante la ejecución. Excluye las pausas entre turnos, por ejemplo la edición manual del plan. Los intervalos usan el reloj monotónico del proceso y se expresan en milisegundos.
- **Primer texto** mide el tiempo hasta el primer fragmento visible. Puede faltar si el turno se interrumpió. En una delegación, el padre presenta los informes reunidos y cada hijo tiene su propia medición.
- **Modelo** identifica el proveedor y una referencia estable del modelo configurado. El nombre se ve localmente. La cronología registra la solicitud y el fin de cada respuesta normal, su duración y el uso disponible. Una solicitud marcada antes de una interrupción puede no haber llegado al proveedor.
- **Herramientas** distingue solicitud, aprobación, decisión, ejecución y resultado según corresponda. El intervalo entre solicitud y resultado incluye la espera de permisos. Un rechazo también cuenta como resultado fallido si el motor lo devolvió así.
- **Subagentes** identifica rol e ID dentro del turno. Cada hijo que termina informa sus consultas observadas, tiempo, herramientas y uso disponible. El grupo paralelo se mide una sola vez. Al cancelar, puede faltar el desglose de los hijos pendientes.
- **Clasificación** registra tiempo, ajuste manual, fallo y uso si la consulta desemboca en un turno confirmado por el usuario. Una clasificación descartada, la evaluación del conjunto de casos y los diagnósticos fuera del chat quedan fuera del informe.

## Tokens y cobertura

Los tokens provienen de los datos del proveedor. Si falta una ronda, el total del turno es desconocido. Cuando falta el uso de la clasificación asociada, se conserva el dato del turno pero se excluye esa tarea parcial del subtotal de esa etapa. Los fallos y cancelaciones conservan la evidencia de las rondas observadas. Los totales de uso incluyen solo turnos completados con datos completos. La cobertura de caché se informa por separado.

En el JSON v1, `summary` resume la ventana, `tasks` agrupa por referencia y `turns` contiene el detalle con los turnos más recientes primero. Cada lista `events` sigue el orden del journal. Los campos `known_*_tokens` suman únicamente las muestras con cobertura indicada en `turns_with_usage` y `turns_with_cache`. Si la cobertura es cero, el consumo es desconocido. Los valores por ronda de `model.completed`, las actualizaciones acumuladas de `usage.updated` y los desgloses de hijos son vistas del mismo consumo. Para evitar duplicados usá los subtotales ya calculados.

No se estiman precios, tokens faltantes, saldo ni límites de una suscripción. El reporte sirve para comparar ejecuciones registradas. La facturación depende del proveedor.

## Privacidad y almacenamiento

La migración v4 añade `events.metric` a [SQLite](sessions.md). La proyección filtra los campos al registrar cada evento y vuelve a validar las etiquetas al leer. Solo se conserva el tiempo del primer fragmento de texto. Las métricas no copian prompts, código, argumentos, resultados, errores crudos, rutas, nombres de servidores MCP, cuentas ni credenciales. Las herramientas externas usan la categoría `mcp`. El historial operativo original sigue siendo sensible y debe protegerse.

El JSON usa referencias de modelo, turno y tarea derivadas de SHA-256 truncado a 16 caracteres hexadecimales. Permiten correlación y pueden revelar coincidencias entre informes. Un nombre de modelo conocido puede reconocerse comparando referencias. Revisá el archivo antes de compartirlo.

La exportación es opcional y local. Gear genera un nombre aleatorio, crea el archivo en modo exclusivo y solicita permisos 0600. En Windows aplican las ACL del usuario. No hay envío de telemetría por red. Al borrar una sesión se eliminan sus métricas de SQLite. Los archivos ya exportados se administran por separado.

## Prueba reproducible

1. Abrí el simulador y habilitá una carpeta temporal con `/workspace RUTA`. Creá allí un archivo `demo.txt` con un texto de prueba.
2. Enviá `/delegate both tool: read_file {"path":"demo.txt"}` y luego `/metrics`. En una sesión nueva deberían verse un turno, cuatro consultas simuladas, dos lecturas y tokens desconocidos.
3. Ejecutá `/metrics trace`. Revisá los dos roles y el tiempo del grupo. Probá `/metrics export` y después `/metrics export confirm`. Verificá que el archivo no contenga la ruta, el comando ni el contenido de prueba.
4. Para medir el costo local del registro ejecutá `go test -run '^$' -bench BenchmarkJournalStream -benchtime=20x -count=3 ./internal/session`. El benchmark incluye los checkpoints del turno en SQLite y excluye la creación y eliminación de la sesión y cualquier llamada de red.

## Aceptación manual

Con un modelo autorizado, compará una tarea directa y una con SDD sobre copias limpias del mismo proyecto. Reabrí la sesión entre etapas y contrastá tiempos y uso con lo que informe el proveedor. Probá rechazar una operación, cancelar otra y revisar su traza desde la sesión recuperada. Registrá versión, SO, modalidad, cobertura de tokens y diferencias observadas sin incluir datos sensibles.
