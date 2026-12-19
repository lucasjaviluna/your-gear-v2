# H6 · Clasificación de tareas

## Usar la clasificación

En el chat, escribí `/classify Revisá los cambios de autenticación` para revisar una tarea. Con `/classify on`, Gear clasifica los mensajes siguientes hasta `/classify off` o hasta salir de ese chat. La opción empieza desactivada. Los comandos locales y el diagnóstico `/test-tool` conservan su flujo.

Cada clasificación hace una solicitud adicional al modelo activo y puede consumir cuota. Se envían únicamente la consigna del clasificador y el texto de la tarea, incluido cualquier texto pegado. El historial, los archivos, las instrucciones de proyecto y las herramientas quedan fuera de esa solicitud. Con el proveedor simulado se usa una regla local por palabras.

La TUI muestra la propuesta y, cuando están disponibles, los tokens de clasificación. Elegí **1** para consulta, **2** para análisis o **3** para cambio. **S** y **C** ajustan la complejidad. La pantalla distingue el ajuste manual de la propuesta original. **Esc** vuelve al editor y **Ctrl+Y** inicia el turno según la ruta visible. Una aprobación posterior de una operación sigue siendo independiente.

| Clase | Complejidad | Ruta después de confirmar |
| --- | --- | --- |
| consulta | ambas | Conversación sin herramientas |
| analisis | ambas | Lectura, listado y búsqueda en el workspace habilitado |
| cambio | simple | Workspace habilitado con sus permisos y aprobaciones habituales |
| cambio | compleja | Propuesta de plan en texto, con acceso de lectura si hay workspace |
| incierta | ambas | Espera corrección o reformulación |

El plan termina en texto. La edición y ejecución de planes corresponde a H7. Una ruta sin herramientas conserva el historial de la conversación durante el turno confirmado. Para iniciar sin historial usá `/new`. Durante la recuperación, completá la revisión y la reconexión al proyecto antes de clasificar. Para continuar con evidencia de recuperación usá el flujo normal con `/classify off`.

## Contrato y límites

`internal/classify.Predict` usa el flujo de texto del proveedor. Solo acepta un array JSON con dos cadenas, por ejemplo `["cambio","compleja"]`. Valida las etiquetas al cierre del flujo y deriva la ruta localmente. Limita la entrada a 16 KiB y la respuesta acumulada a 512 bytes, con un plazo de 30 segundos. Estos límites locales no fijan la facturación del proveedor.

Un error, una llamada de herramienta, un formato inesperado o un tiempo agotado dejan la tarea sin ruta ejecutable. La selección manual parte de complejidad alta si falta el nivel. Cancelar descarta respuestas tardías. La clasificación previa no abre un turno SQLite. El ajuste se muestra en la conversación actual y no se restaura al reabrir una sesión.

## Evaluación v1

El [dataset](../internal/classify/dataset-v1.json) contiene 16 triples de tarea, clase y complejidad. Hay cuatro casos por clase. Para reproducir la referencia local ejecutá `go run ./cmd/classify-eval`. Para evaluar el perfil actual usá `/classify eval` y después `/classify eval confirm`. Esto puede realizar 16 solicitudes consecutivas con costo. Esc permite interrumpirlas. Registrá modelo, fecha y resultados para comparar versiones.

La precisión divide aciertos por predicciones de la clase y el recall divide aciertos por casos reales de la clase. Un guion indica denominador cero. Los fallos de protocolo cuentan como errores y se informan por separado. Una predicción explícita de clase incierta es válida.

| Simulador local v1 | Precisión | Recall |
| --- | --- | --- |
| consulta | 100 % | 100 % |
| analisis | 100 % | 75 % |
| cambio | 100 % | 100 % |
| incierta | 80 % | 100 % |

La referencia local acertó 15/16 en clase, 15/16 en complejidad y 15/16 en ruta, con cero fallos de protocolo. El conjunto es pequeño y la regla local solo sirve para reproducir el recorrido. Falta medir cada modelo real.

## Aceptación interactiva pendiente

- Con el simulador y un workspace temporal, clasificar una corrección, cambiarla a análisis y confirmar que solo se ofrecen herramientas de lectura.
- Clasificar una migración, verificar la ruta de plan y cancelar. Volver a editar y confirmar que se conserva la revisión.
- Enviar una tarea ambigua, comprobar que Ctrl+Y queda bloqueado y elegir clase manualmente. Verificar que un cambio simple sin workspace queda bloqueado.
- Con un perfil autorizado, revisar consumo, cancelación, error del proveedor y evaluación. Confirmar que cambiar de perfil descarta una respuesta tardía.
