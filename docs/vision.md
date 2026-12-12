# Visión y filosofía

## Misión
Construir un harness de IA para ingeniería de software que pueda instalar y operar cada desarrollador, fácil de configurar, robusto, extensible y transparente. El usuario controla qué modelo trabaja, qué recursos puede tocar, cómo se resuelven tareas y cómo se consumen sus recursos.

## Problema y aprendizaje de V1
Una interfaz confusa, un onboarding que no permite recuperarse y una dependencia fuerte de otro motor reducen la utilidad del producto. V2 aprovecha las lecciones, pero no hereda automáticamente la arquitectura ni el código de V1.

## Principios
1. Motor agéntico propio, en Go; interfaces pequeñas en los límites de IO.
2. API key y suscripción son modalidades de primera clase cuando exista soporte autorizado. Nunca cambiar de identidad, plan o facturación sin aprobación explícita.
3. Local-first: control de archivos, datos y credenciales por el usuario.
4. Seguridad por defecto: permisos verificables, cancelación, secretos protegidos y fallos recuperables.
5. Experiencia de usuario como requisito funcional, no un añadido tardío.
6. Modularidad práctica: componentes opcionales, evitar abstracciones anticipadas y servicios innecesarios.
7. Decisiones y estado observables: modelo, consumo, herramientas, tarea, plan y resultados.
8. Portabilidad: Windows, Linux y macOS; instalación sencilla.
9. No prometer capacidades sin validación real.

## Alcance
Conversación y coding agent; herramientas de workspace; gestión de sesiones/contexto; clasificación LLM; planificación y SDD opcional; memoria YTK opcional; MCP, skills, subagentes; telemetría y recuperación.

Fuera del alcance inicial: hosting multiusuario, marketplace, interfaz web, sandbox universal, entrenar modelos, emular clientes privados o garantizar acceso a cualquier suscripción. Los motores externos son complementos opcionales, no el camino principal.

## Éxito
- Un desarrollador instala, inicia sesión, selecciona un modelo y resuelve una tarea real sin pasos manuales ocultos.
- Puede cancelar, recuperar errores y retomar una sesión sin perder control.
- Puede desactivar memoria o MCP sin romper el flujo básico ni borrar datos.
- Puede comparar con evidencia tareas con/sin SDD, latencia, uso de tokens y calidad del resultado.
- Los límites, costos y capacidades desconocidos se muestran como desconocidos.
