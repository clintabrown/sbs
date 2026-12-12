FROM swaggerapi/swagger-ui:v5.36.0

COPY nginx.conf /etc/nginx/conf.d/default.conf

RUN sed -i \
    's|https://petstore.swagger.io/v2/swagger.json|/openapi.yaml|' \
    /usr/share/nginx/html/swagger-initializer.js

ENTRYPOINT ["nginx", "-g", "daemon off;"]
