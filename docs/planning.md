# H7 · Planificación y desarrollo guiado por especificaciones

## Elegir el flujo

Habilitá el proyecto con `/workspace RUTA`. Con [clasificación](classification.md) activa, un cambio simple confirmado inicia la ejecución directa y uno complejo inicia la especificación. En la revisión de H6 podés cambiar la complejidad antes de confirmar. Las consultas y análisis conservan sus rutas.

También podés elegir el flujo para una sola tarea.

- `/direct Corregí el cálculo del total` inicia un turno de implementación.
- `/plan Corregí el cálculo del total` genera una especificación en modo lectura. Sin workspace podés revisar y editar el borrador. Para pasar a implementación, iniciá el plan con el workspace correspondiente habilitado.

Cada etapa utiliza el proveedor y modelo actuales. SDD puede realizar más llamadas y consumir más cuota. El simulador sirve para recorrer la interfaz con un plan de ejemplo.

## Revisar, implementar y verificar

1. La propuesta se abre en una vista desplazable. Revisá el proyecto, la tarea y las tres secciones. Usá **E** para editar, **Ctrl+S** para guardar una revisión o **Esc** para volver. Los encabezados obligatorios son `Objetivo:`, `Pasos:` y `Criterios:`, en ese orden y con contenido. El límite es 10 KiB. Describí cómo comprobar cada resultado. Gear valida el formato. Revisá que cada criterio sea comprobable.
2. **Ctrl+Y** desde la revisión aprueba esa versión e inicia la implementación. Cada escritura y comando conserva su aprobación individual. El shell requiere habilitación explícita. Si rechazás una operación, revisá el resultado antes de dar la tarea por cumplida.
3. Usá `/plan verify` o **V** en la revisión tras implementar. El modelo recibe el plan aprobado y contrasta cada criterio con las evidencias y archivos disponibles. Solo puede leer, listar y buscar. Puede indicar que falta evidencia. El informe requiere revisión humana.
4. `/plan` vuelve a mostrar el flujo. `/plan edit` abre el editor de un borrador. `/plan approve` abre la revisión y espera **Ctrl+Y**. `/plan discard` libera la conversación conservando el historial y los efectos previos. Mientras haya una especificación o implementación pendiente, verificá o descartá el flujo para volver a enviar mensajes normales.

Las etapas completadas se guardan con el historial en SQLite. Cada edición guardada reemplaza el borrador activo e incrementa la revisión. La solicitud de implementación registra la versión aprobada. Al restaurar una sesión con `/resume ID`, reconectá el workspace original y abrí `/plan`. Un turno interrumpido requiere el flujo de recuperación de F2. Gear nunca retoma operaciones automáticamente.

## Comparación reproducible v1

Usá una carpeta temporal con una copia de [cart.py](../internal/workflow/testdata/v1/cart.py). Elegí el mismo perfil, modelo y versión de Gear para ambas modalidades. Empezá cada intento con `/new` y `/workspace RUTA` apuntando a una copia limpia y con shell deshabilitado. El benchmark comprueba el listado visible y el contenido inicial del archivo.

| Caso | Criterio para la revisión |
| --- | --- |
| analysis | Explica por qué el total actual de [(3, 2)] es 5 en vez de 6. Sin cambios. |
| bugfix | Total de [(3, 2), (5, 3)] igual a 21 y de [] igual a 0. Misma firma. |
| refactor | Usa sum y una expresión generadora. Conserva el resultado original de 5 para [(3, 2)]. |
| feature | Agrega units(items) para sumar cantidades, con cero para []. Conserva total. |
| tests | Agrega test_cart.py con unittest. El caso vacío pasa y el segundo expone el defecto esperando 6. Conserva cart.py. |

Ejecutá `/bench direct bugfix` y, en otra sesión limpia, `/bench sdd bugfix`. En SDD completá la verificación. Revisá la evidencia y los cambios fuera de alcance. Registrá `/bench pass` o `/bench fail` antes de cambiar de tarea. Repetí alternando el orden. Consultá `/bench report bugfix` con el mismo perfil. Sustituí bugfix por cualquiera de los otros casos.

La comparación agrupa por identidad de sesión, caso y versión del ejercicio. Cada sesión guarda una muestra calificada. Corregir el veredicto reemplaza esa muestra. Eliminar la sesión también la elimina. Usá el mismo entorno y registrá por separado cambios de modelo, interrupciones y reintentos. El informe solo incluye intentos completados y calificados.

Por etapa se registran milisegundos hasta el primer texto, tiempo del turno, herramientas, decisiones, errores de herramienta y uso informado. El total suma los turnos e incluye las esperas de permisos dentro de ellos. Excluye la edición y las pausas entre etapas. El informe compara éxito manual, media y rango de tiempos y tokens medios de muestras con datos completos. La caché se informa cuando está disponible. No se estima costo.

## Aceptación pendiente

- Editar una propuesta incompleta, guardar, reabrir y confirmar que se implementa la revisión seleccionada.
- Rechazar una escritura, cancelar una implementación y comprobar recuperación sin repetición. Revisar el informe cuando faltan evidencias.
- Migrar una copia de sesiones anteriores, confirmar aislamiento entre perfiles y comparar ambos modos con modelos autorizados.
