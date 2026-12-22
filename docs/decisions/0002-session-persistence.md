# ADR 0002 — Persistencia operacional de YG2 y memoria YTK separadas

- Estado: aceptada por el usuario.
- Fecha: 2026-12-13.
- Alcance: H3, H8 y recuperación posterior.

## Contexto

YTK ofrece memoria agéntica local, SQLite/FTS5, lifecycle, sesiones con resumen y conocimiento curado. No pretende almacenar transcripts completos ni checkpoints de ejecución del harness. Su core Go es interno; los contratos de consumo son MCP y CLI.

## Decisión

YG2 tendrá su propia SQLite para sesiones operacionales mediante `SessionStore`. Se prefiere `database/sql` con `modernc.org/sqlite` (sin CGO; versión y dependencias por validar en H3.A). Ubicación en datos privados de aplicación, no en repositorios de trabajo ni en la base de YTK. Migraciones numeradas, transacciones, control de concurrencia, permisos locales y manejo de fallos explícito. La base no debe almacenar credenciales de autenticación.

H3 almacena historial estructurado, estado de turno, llamadas/resultados, eventos relevantes y checkpoints. El registro de intención y el resultado de una acción no constituyen una transacción atómica con el filesystem o proceso externo: después de una caída, una intención sin resultado confirmado se trata como efecto incierto y requiere revisión. No se reejecutan acciones ambiguas ni se reconstruyen aprobaciones vivas. Se registra solo la evidencia de decisiones; la autorización nueva es explícita. Se protege el historial como dato potencialmente sensible; no se promete cifrado en reposo hasta implementar y validar tal capacidad.

YTK seguirá siendo un producto opcional para memoria curada, decisiones, preferencias, descubrimientos y resúmenes. H8 implementa `MemoryConnector` usando contratos públicos MCP/CLI según operación, y correlaciona la sesión local con identificadores externos opcionales. No se accede a su SQLite directamente, no se comparten migraciones ni se exporta el transcript íntegro. Ante ausencia, desactivación o fallo de YTK, las sesiones locales siguen disponibles. Al reactivar YTK se reutiliza su almacenamiento existente compatible, sin borrar datos.

El contexto de plataforma de H2 se genera por turno desde el host actual y se antepone a cada ronda; no se persiste como mensaje de conversación. H3 lo reconstruye tras reanudar; H4 lo incorpora al presupuesto de contexto.

## Alternativas descartadas

- Usar YTK como almacén obligatorio de sesiones completas: mezcla responsabilidades y elimina operación autónoma.
- Compartir DB o acceder al esquema SQLite interno de YTK: acopla migraciones y rompe su frontera de dominio.

## Verificación

H3 debe demostrar persistencia y reanudación con YTK ausente, reinicio de proceso, fallos de almacenamiento, aislamiento de sesiones y manejo seguro de efectos inciertos. H8 debe demostrar activación/desactivación/reactivación y fallos aislados sin pérdida del historial operacional.

## Implementación H3

Se utiliza `modernc.org/sqlite` v1.58.0 para Go 1.26.x. Se adopta lock de proceso por almacén como estrategia simple para impedir recuperación concurrente sobre un turno vivo. Historial de turnos completos separado del journal de eventos; los parciales se inspeccionan y no se reenvían automáticamente. Ver [sesiones](../sessions.md).

## Implementación H8

El servidor YTK asigna la propiedad de sesión al proceso MCP. Cada guardado abre una sesión corta y la termina en el mismo proceso. Las notas llevan el identificador de la conversación de Gear y Gear registra la última sesión externa confirmada. Esta relación permite múltiples guardados sin mantener procesos vivos ni reanudar sesiones ajenas. Una interrupción entre ambos commits puede dejar una nota sin vínculo local. No hay transacción distribuida ni reintento automático. Ver [procedimiento y recuperación](../memory.md).
