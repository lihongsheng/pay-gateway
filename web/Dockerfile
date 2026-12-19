FROM node:20-alpine AS build
WORKDIR /src
COPY package*.json ./
RUN npm ci --no-fund --no-audit
COPY . .
RUN VITE_INSTALL_COMPOSE=true npm run build

FROM nginx:1.29.6-alpine
COPY nginx.local.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
