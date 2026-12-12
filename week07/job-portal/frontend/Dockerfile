FROM node:22-alpine AS build
WORKDIR /app
COPY . .
RUN if [ ! -f dist/index.html ]; then npm ci && npm run build; fi
FROM nginx:alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist/ /usr/share/nginx/html/
EXPOSE 80
