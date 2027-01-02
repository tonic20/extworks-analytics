import SwaggerUI from 'swagger-ui-dist/swagger-ui-bundle.js'
import 'swagger-ui-dist/swagger-ui.css'
import './styles.css'

SwaggerUI({
  dom_id: '#swagger-ui',
  url: '/admin/openapi.yaml',
  deepLinking: true,
  validatorUrl: null,
  supportedSubmitMethods: [],
  plugins: [{ components: { authorizeBtn: () => null, authorizeOperationBtn: () => null } }],
})
