# Proveedores y autenticación

Requisito: soportar API key y acceso por suscripción autorizado desde el Hito 0, sin depender obligatoriamente de otro harness.

## Matriz de proveedores

| Proveedor | API key | Suscripción / ruta |
|---|---|---|
| OpenAI | Responses API oficial implementada en H0.B, aceptación manual OK (2026-12-13) | Sign in with ChatGPT para OSS/local implementado en H0.C, aceptación manual OK (2026-12-13) |
| GitHub Copilot | BYOK según SDK | SDK oficial, motor externo opcional H5 |
| Anthropic | API oficial Messages, H5.A | No ofrecer login Claude.ai de terceros; restricciones explícitas |
| Gemini | API oficial, evaluar H5 | No comprometida; verificar autorización específica |
| OpenRouter | API key, evaluar H5 | No comprometida |
| Ollama | HTTP local en loopback, sin credenciales, H5.A | No requiere suscripción al ejecutar localmente |

Fuentes oficiales (consultadas 2026-12-12):
- [OpenAI: ChatGPT plan usage para OSS/local](https://developers.openai.com/siwc/token-sharing-open-source)
- [GitHub: autenticación del SDK](https://docs.github.com/en/copilot/how-tos/copilot-sdk/auth/authenticate)
- [Anthropic: legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)

## OpenAI
La documentación de OpenAI contempla inferencia elegible mediante Responses API con autorización del plan de ChatGPT para apps OSS/locales. No otorga acceso a chats personales. El soporte documentado no demuestra que nuestro cliente ya funcione ni que todo modelo o endpoint sea elegible.

H0.C implementa el [registro y login OAuth para apps abiertas](https://developers.openai.com/siwc/token-sharing-open-source/sign-in). H0.D registra la ejecución con cuentas reales, restricciones y capacidades verificadas.

Mantener transportes diferenciados si las modalidades requieren headers o parámetros distintos. API key utiliza la API oficial y no hereda autorización de suscripción.

## API key en H0.B

El perfil define identificador, proveedor, modalidad y modelo. Su JSON se guarda en el directorio de configuración del usuario bajo `your-gear/profiles`. Cada perfil recibe una referencia aleatoria para su credencial en el keyring. En Windows se usa Credential Manager, en macOS Keychain y en Linux Secret Service. En entornos sin keyring disponible, `--ephemeral` permite ingresar la clave para la ejecución actual. El simulador se inicia con `gear`; la modalidad de API se selecciona con `--profile`. La CLI no lee `OPENAI_API_KEY` ni acepta credenciales por argumentos.

`gear login` consulta el modelo en la API de OpenAI antes de escribir en el keyring. La clave requiere permiso de lectura de Models para el ingreso y acceso a Responses para conversar. La visibilidad del modelo en Models se verifica por separado de su compatibilidad con Responses. Si falla la validación durante la rotación, la clave anterior se conserva. El logout elimina la copia local. Para terminar el uso de una clave en una sesión ya abierta, cerrá esa ejecución o revocá la clave desde OpenAI.

Cada turno llama a Responses con `store: false`, un límite de 4096 tokens de salida y un timeout de tres minutos. Envía los turnos de texto completados de la ejecución para que el modelo tenga contexto. La TUI muestra uso reportado por turno y señala cuando falta. Los errores requieren reintento explícito. Las herramientas y la persistencia de conversaciones corresponden a hitos posteriores.

### Prueba real de API key

Con un proyecto autorizado y un modelo que admita Responses, seguí el [flujo del README](../README.md#usar-openai-con-api-key). Verificá inicio de sesión, respuesta en streaming, uso reportado si está disponible, cancelación y un nuevo turno. Cerrá y relanzá `gear` para verificar la recuperación desde el keyring, luego probá logout y el modo efímero. Registrá SO, commit, modelo, modalidad y resultados. La prueba utiliza la cuota o facturación del proyecto. Guardá la evidencia sin registrar la API key.

Para el spike de tool calling ejecutá `gear test-tool --profile trabajo` (o agregá `--ephemeral`). Comprobá que aparezca el resultado de la función y el mensaje de finalización. Es una prueba aislada, no un agente con herramientas generales.

## Perfiles y secretos
- Perfil = ID local, proveedor, modalidad, cuenta/workspace cuando corresponda, referencia de secreto y modelo seleccionado.
- Keyring nativo de Windows/macOS/Linux; si no está disponible, explicar y permitir reintento o uso efímero. No guardar secretos en texto plano por defecto.
- No pasar secretos a prompts, logs, herramientas, MCP, memoria ni subprocesos innecesarios.
- Configuración sin secretos, escritura atómica; logout local y revocación cuando esté soportada.
- Serializar refresh concurrentes por perfil; ante expiración irrecuperable pedir reautorización.
- No extraer tokens de clientes privados ni imitar sus protocolos.
- No cambiar a API key, otra cuenta o modelo con diferente costo sin confirmación. No reintentar indefinidamente un 401/403/429; explicar límites y alternativas.

## Plan de ChatGPT en H0.C

Cada perfil representa una conexión. El navegador permite escoger la cuenta y el workspace, y OpenAI emite el ID de cliente del registro. El callback en `127.0.0.1` valida state y usa PKCE S256. El ID token se verifica con el JWKS de OpenAI, issuer, audiencia, vencimiento y nonce. Al reautorizar se exige el sujeto de la conexión guardada. Se conserva un UUID opaco y estable para el host y se usa el cliente emitido para renovar o cerrar la sesión.

La sesión se guarda cifrada y se reemplaza de forma atómica. La llave de cifrado de cada perfil vive en el keyring nativo y la renovación se serializa entre procesos. La modalidad requiere `resource.invoke` y `chatgpt.tokens.use.direct` antes de consultar el catálogo o generar texto. Un login con identidad verificada y permiso de plan ausente queda guardado para pedir consentimiento más adelante. El logout intenta revocar el refresh token mediante discovery y conserva la identidad y el cliente para un futuro login. Se informa si quedó pendiente confirmar la revocación remota.

`gear doctor --profile PERFIL` muestra el estado local. Con `--online` verifica el acceso al catálogo del plan. El catálogo muestra los modelos visibles de la cuenta y la TUI usa el slug elegido. Los turnos usan el endpoint público Responses, envían el historial de texto necesario, mantienen `store: false` y se reciben por streaming. Los errores del plan conservan el estado HTTP, la forma del error, los códigos reconocidos y el ID de solicitud cuando está disponible. El consumo del plan se consulta en [Ajustes de ChatGPT → Uso](https://chatgpt.com/settings/usage). [Modelos e inferencia](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference) · [Límites de la preview](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations)

### Prueba real del plan

Seguí el [flujo del README](../README.md#usar-el-plan-de-chatgpt) con una cuenta autorizada. Registrá workspace, modalidad, modelo y resultados sin copiar códigos ni tokens. Confirmá el catálogo, un turno que llega a `response.completed`, la continuidad tras reiniciar, una renovación, el permiso denegado y el cierre de sesión. Revisá el consumo del plan en ChatGPT. H0.D registra esta evidencia y prueba tool calling por separado.

Ejecutá `gear test-tool --profile personal --model MODELO` para comprobar la función inocua y su resultado correlacionado. Registrá si el modelo y plan admiten la capacidad; un rechazo no demuestra que la ruta esté validada.

## Gate de aceptación H0

**Resultado de aceptación (2026-12-13): OK**, según confirmación del responsable del proyecto. Ver [registro de aceptación H0–H4](quality.md#registro-de-aceptación-h0h4). Los procedimientos se conservan para futuras regresiones; no se dispone de un desglose de resultados por entorno.

Validar con cuentas reales autorizadas, sin publicar credenciales:
1. Inicio de sesión y conversación con streaming con API key.
2. Inicio de sesión ChatGPT, consentimiento, persistencia y conversación con streaming sin API key configurada para ese perfil.
3. Tool calling estructurado: recibir llamada de prueba, devolver resultado correlacionado, obtener respuesta final (herramienta inocua de prueba).
4. Reinicio y renovación, cancelación del login, credenciales revocadas y reautenticación.
5. Modelo no elegible, errores de red, límites del plan y ausencia de keyring: error claro con salida/reintento.
6. Evidencia de modalidad utilizada y ausencia de fallback silencioso; tokens si se informan, desconocidos en otro caso.
7. Registrar versiones, resultados y restricciones; comprobar términos vigentes.

Si la ruta directa no supera el gate, marcar H0 bloqueado o ajustar explícitamente el alcance con decisión documentada. Un adaptador oficial externo puede evaluarse como alternativa, pero no se presentará como equivalente a inferencia directa ni se dará por validada la suscripción.

## H5.A: Anthropic y Ollama

- Anthropic: `POST /v1/messages` con SSE, `GET /v1/models` para catálogo y acceso al modelo; API key explícita en keyring o efímera. Tool use correlacionado por ID y resultados en bloques de usuario. Entrada total incluye tokens no cacheados, lectura y creación de caché cuando se reportan; caché leída separada. No se habilita extended thinking ni caché explícita. 
- Ollama: `POST /api/chat` con NDJSON, `GET /api/tags` y `POST /api/show`. Endpoint fijo en 127.0.0.1:11434, sin proxies, redirects, credenciales ni fallback de YG2. El servicio Ollama debe estar instalado y el modelo disponible. El usuario debe seleccionar un modelo local, no uno cloud; loopback no garantiza que el daemon no use red. IDs sintéticos locales correlacionan los resultados mediante el nombre de la herramienta. La API no fuerza la elección de herramienta; si el diagnóstico requiere una llamada y no llega, falla explícitamente. Uso de prompt y generación reportado; caché desconocida.
- Ambos: límites, aprobaciones, SQLite y cancelación del runtime sin cambios; timeout por solicitud de tres minutos, máximo de salida 4096, errores sin cuerpos remotos ni secretos. Catálogo no garantiza capacidades; no se exponen bloques de razonamiento no representables por el contrato actual. No hay reintentos ni fallback automáticos.

Referencias: [Anthropic streaming](https://platform.claude.com/docs/en/build-with-claude/streaming), [Ollama tool calling](https://docs.ollama.com/capabilities/tool-calling), [Ollama API](https://docs.ollama.com/api).

### Aceptación H5.A

Con un perfil de cada proveedor, confirmar creación y diagnóstico desde TUI, catálogo, streaming de una conversación, cancelación, turno posterior, `/test-tool` y tarea de workspace con aprobación/rechazo, reinicio y recuperación de sesión. Probar Anthropic con credencial rechazada y efímera; Ollama detenido y modelo ausente; confirmar que no hay fallback ni acceso al keyring para Ollama. Registrar versión de Gear/Ollama, modelo, sistema y uso reportado sin secretos. Repetir con modelos compatibles y registrar incompatibilidades. Los fixtures no sustituyen el smoke real. Validaciones de este incremento pendientes.

## H5.B: Gemini y OpenRouter

Gemini Developer API (no Vertex ni suscripción): endpoint OpenAI-compatible en generativelanguage.googleapis.com/v1beta/openai. OpenRouter: api/v1/chat/completions y catálogo models. Ambos usan Bearer con la API key del perfil; validación de OpenRouter consulta /key antes de verificar el catálogo público. La presencia en catálogo no prueba cuota ni capacidades de inferencia. Endpoints fijos, sin redirects ni proxy de entorno; sin lectura de claves por defecto. OpenRouter puede elegir infraestructura para el modelo seleccionado; Gear no configura modelos alternativos, deshabilita allow_fallbacks y solicita require_parameters. Revisar políticas de privacidad y facturación antes de enviar datos de empresa.

SSE requiere finish_reason compatible y [DONE]; no emite llamadas hasta validar cierre, identificadores y argumentos. Reporta tokens/caché solo cuando disponibles. No reintenta automáticamente. No conserva firmas de pensamiento ni reasoning_details: si aparecen campos opacos reconocidos, falla antes de entregar llamadas. Elegir modelos que no requieran ese estado; no se garantiza paridad Gemini 3 o modelos de razonamiento. Catálogo no certifica compatibilidad.

Referencias: [Gemini OpenAI compatibility](https://ai.google.dev/gemini-api/docs/openai), [OpenRouter Chat Completions](https://openrouter.ai/docs/api/api-reference/chat/send-chat-completion-request), [OpenRouter streaming](https://openrouter.ai/docs/api/reference/streaming).

Aceptación: crear y conectar perfiles, verificar credencial incorrecta, catálogo, modo efímero, cancelación, /test-tool, tarea de workspace con aprobación y rechazo, recuperación SQLite y consumo; registrar modelo exacto, OS y errores sin secretos. Pendiente de ejecución real.

## H5.C: Copilot SDK opcional

El SDK oficial delega el ciclo agéntico al runtime de Copilot, a diferencia de un transporte de inferencia. Se incorpora un módulo de diagnóstico independiente que exige autorización explícita y token compatible con el SDK, muestra catálogo y permite un smoke fijo. Usa ModeEmpty, directorio temporal y rechazo de permisos. No usa la suscripción de ChatGPT ni credenciales de otros perfiles; no hay BYOK en este spike. No se exponen workspace, MCP, tools ni conversaciones Gear. No equivale a sandbox de SO. Integración de ejecución y TUI, persistencia, tokens y presupuesto compartido bloqueados hasta evidencia real y diseño de runtime externo. Ver [experimento](../experiments/copilot-sdk/README.md) y [agent loop oficial](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/agent-loop).
