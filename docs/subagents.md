# H10 · Subagentes de planificación y revisión

Abrí `/workspace RUTA` y elegí qué necesitás. Incluí en la tarea los archivos o criterios relevantes. Cada rol empieza desde cero con el mismo perfil y modelo del chat. Con un proveedor real las consultas consumen cuota.

| Comando | Resultado esperado |
| --- | --- |
| `/delegate planner Agregá paginación al listado de siniestros` | Propuesta de pasos, archivos, riesgos y criterios de aceptación. |
| `/delegate reviewer Revisá el cálculo del total en cart.py y buscá casos límite` | Hallazgos por impacto, evidencia y pruebas sugeridas. |
| `/delegate both Evaluá la cancelación de turnos en internal/agent` | Dos análisis independientes del estado actual, en paralelo. |

El revisor de `both` no recibe la propuesta del planificador. Para revisar una propuesta concreta, incluí su texto o la ruta en la tarea. Gear presenta los informes en orden fijo, primero planner y después reviewer. El coordinador los reúne localmente sin otra consulta al modelo.

El comando omite la clasificación automática. Una propuesta es orientativa. Para iniciar el flujo con edición, aprobación y verificación usá [`/plan`](planning.md). Si ya hay un plan pendiente, completalo o descartalo antes de delegar. Durante una recuperación tenés que reconciliar primero la sesión.

## Qué puede ver cada rol

- Recibe la tarea escrita después del rol, su instrucción específica y las convenciones de `AGENTS.md` de la raíz, si existen.
- Solo dispone de las herramientas de lectura del workspace habilitado que el padre tiene disponibles. Puede leer archivos, listar directorios y buscar texto. Estos datos pueden llegar al proveedor del perfil. Elegí la raíz con cuidado.
- El historial, los resúmenes, las aprobaciones, las notas de YTK y la skill activa quedan fuera del contexto inicial. Los dos roles pueden leer los mismos archivos. No tienen acceso a escritura, edición, shell, MCP ni delegación recursiva.
- La sesión guarda el comando y el informe final. Un informe puede reproducir contenido del proyecto y formar parte de futuras consultas del chat. Las llamadas internas y sus resultados crudos quedan fuera del historial del padre.

## Presupuesto y cancelación

| Límite de la TUI | Un rol | Ambos roles, por rol |
| --- | ---: | ---: |
| Solicitudes al modelo | 12 | 6 |
| Llamadas a herramientas | 10 | 5 |
| Tokens informados de entrada y salida | 100 000 | 50 000 |
| Texto generado, incluidas rondas intermedias | 32 KiB | 32 KiB |

El turno completo tiene cinco minutos. Las cuotas se reservan antes de iniciar cada rol y el sobrante no se transfiere. Cada solicitud conserva el límite de contexto del modelo. Gear comprueba los tokens al recibir el uso del proveedor, por lo que el límite no garantiza un tope de facturación. Si falta el uso de una ronda, el total figura como desconocido en perfiles que muestran tokens.

La TUI muestra rol e ID. `/session` permite consultar los eventos del último turno y el consumo informado por cada rol que terminó correctamente. Los ID numéricos son locales al proceso y se interpretan dentro del turno guardado.

**Esc** o **Ctrl+C** cancelan el grupo. Si un rol falla, se cancela el trabajo pendiente. El coordinador espera el cierre de los ciclos antes de finalizar. Un turno fallido o cancelado conserva el historial confirmado y requiere revisión en **F2**. No se reanudan consultas automáticamente. Cancelar no devuelve cuota ya consumida.

## Prueba con el simulador

1. Creá una carpeta de prueba con un archivo `demo.txt` que contenga una palabra reconocible. Abrí Gear, elegí el simulador y habilitá esa carpeta con `/workspace RUTA`.
2. Enviá `/delegate both tool: read_file {"path":"demo.txt"}`. Verificá la palabra en ambos informes, con roles e ID distintos. El simulador reproduce las lecturas y permite probar la interfaz. La calidad de los análisis requiere un modelo real.
3. Consultá `/session` y verificá dos inicios y dos finalizaciones. Enviá `/delegate both tarea lenta`, presioná **Esc** mientras está en curso y revisá la sesión en **F2**.

## Aceptación manual

Con un proyecto de prueba y un perfil autorizado, comprobá los tres modos, la precisión de las referencias a archivos y la calidad de los criterios. Probá pedir una escritura con shell habilitado y verificá que el archivo siga intacto. Contrastá el uso informado con el proveedor cuando esté disponible. Probá la cancelación y la reapertura de la sesión. Registrá SO, modelo, resultado y observaciones sin secretos.
