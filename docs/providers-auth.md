# Proveedores y autenticación

Requisito: soportar API key y acceso por suscripción autorizado desde el Hito 0, sin depender obligatoriamente de otro harness.

## Matriz de proveedores

| Proveedor | API key | Suscripción / ruta |
|---|---|---|
| OpenAI | Responses API oficial implementada en H0.B, prueba real pendiente | Sign in with ChatGPT para OSS/local; validar elegibilidad y capacidades H0 |
| GitHub Copilot | BYOK según SDK | SDK oficial, motor externo opcional H5 |
| Anthropic | API oficial | No ofrecer login Claude.ai de terceros; restricciones explícitas |
| Gemini | API oficial, evaluar H5 | No comprometida; verificar autorización específica |
| OpenRouter | API key, evaluar H5 | No comprometida |
| Ollama | Local, credenciales según instalación | No requiere suscripción al ejecutar localmente |

Fuentes oficiales (consultadas 2026-12-12):
- [OpenAI: ChatGPT plan usage para OSS/local](https://developers.openai.com/siwc/token-sharing-open-source)
- [GitHub: autenticación del SDK](https://docs.github.com/en/copilot/how-tos/copilot-sdk/auth/authenticate)
- [Anthropic: legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)

## OpenAI
La documentación de OpenAI contempla inferencia elegible mediante Responses API con autorización del plan de ChatGPT para apps OSS/locales. No otorga acceso a chats personales. El soporte documentado no demuestra que nuestro cliente ya funcione ni que todo modelo o endpoint sea elegible.

H0: implementar registro OAuth conforme al flujo oficial, identidad de host estable y opaca (ext_agent_host_id), scopes mínimos, selección de workspace y consentimiento. Usar PKCE y state según las especificaciones oficiales; callback loopback seguro si admitido. Guardar identificadores y credenciales de forma separada, respetar expiración, rotación, renovación y revocación. Verificar scopes, headers, registro, endpoints y catálogo en las guías actuales durante implementación; no reutilizar client IDs ajenos.

Mantener transportes diferenciados si las modalidades requieren headers o parámetros distintos. API key utiliza la API oficial y no hereda autorización de suscripción.

## API key en H0.B

El perfil define identificador, proveedor, modalidad y modelo. Su JSON se guarda en el directorio de configuración del usuario bajo `your-gear/profiles`. Cada perfil recibe una referencia aleatoria para su credencial en el keyring. En Windows se usa Credential Manager, en macOS Keychain y en Linux Secret Service. En entornos sin keyring disponible, `--ephemeral` permite ingresar la clave para la ejecución actual. El simulador se inicia con `gear`; la modalidad de API se selecciona con `--profile`. La CLI no lee `OPENAI_API_KEY` ni acepta credenciales por argumentos.

`gear login` consulta el modelo en la API de OpenAI antes de escribir en el keyring. La clave requiere permiso de lectura de Models para el ingreso y acceso a Responses para conversar. La visibilidad del modelo en Models se verifica por separado de su compatibilidad con Responses. Si falla la validación durante la rotación, la clave anterior se conserva. El logout elimina la copia local. Para terminar el uso de una clave en una sesión ya abierta, cerrá esa ejecución o revocá la clave desde OpenAI.

Cada turno llama a Responses con `store: false`, un límite de 4096 tokens de salida y un timeout de tres minutos. Envía los turnos de texto completados de la ejecución para que el modelo tenga contexto. La TUI muestra uso reportado por turno y señala cuando falta. Los errores requieren reintento explícito. Las herramientas y la persistencia de conversaciones corresponden a hitos posteriores.

### Prueba real de API key

Con un proyecto autorizado y un modelo que admita Responses, seguí el [flujo del README](../README.md#usar-openai-con-api-key). Verificá inicio de sesión, respuesta en streaming, uso reportado si está disponible, cancelación y un nuevo turno. Cerrá y relanzá `gear` para verificar la recuperación desde el keyring, luego probá logout y el modo efímero. Registrá SO, commit, modelo, modalidad y resultados. La prueba utiliza la cuota o facturación del proyecto. Guardá la evidencia sin registrar la API key.

## Perfiles y secretos
- Perfil = ID local, proveedor, modalidad, cuenta/workspace cuando corresponda, referencia de secreto y modelo seleccionado.
- Keyring nativo de Windows/macOS/Linux; si no está disponible, explicar y permitir reintento o uso efímero. No guardar secretos en texto plano por defecto.
- No pasar secretos a prompts, logs, herramientas, MCP, memoria ni subprocesos innecesarios.
- Configuración sin secretos, escritura atómica; logout local y revocación cuando esté soportada.
- Serializar refresh concurrentes por perfil; ante expiración irrecuperable pedir reautorización.
- No extraer tokens de clientes privados ni imitar sus protocolos.
- No cambiar a API key, otra cuenta o modelo con diferente costo sin confirmación. No reintentar indefinidamente un 401/403/429; explicar límites y alternativas.

## Gate de aceptación H0
Validar con cuentas reales autorizadas, sin publicar credenciales:
1. Inicio de sesión y conversación con streaming con API key.
2. Inicio de sesión ChatGPT, consentimiento, persistencia y conversación con streaming sin API key configurada para ese perfil.
3. Tool calling estructurado: recibir llamada de prueba, devolver resultado correlacionado, obtener respuesta final (herramienta inocua de prueba).
4. Reinicio y renovación, cancelación del login, credenciales revocadas y reautenticación.
5. Modelo no elegible, errores de red, límites del plan y ausencia de keyring: error claro con salida/reintento.
6. Evidencia de modalidad utilizada y ausencia de fallback silencioso; tokens si se informan, desconocidos en otro caso.
7. Registrar versiones, resultados y restricciones; comprobar términos vigentes.

Si la ruta directa no supera el gate, marcar H0 bloqueado o ajustar explícitamente el alcance con decisión documentada. Un adaptador oficial externo puede evaluarse como alternativa, pero no se presentará como equivalente a inferencia directa ni se dará por validada la suscripción.
