FROM node:18-alpine
WORKDIR /app
# Copiamos los archivos de dependencias desde la raíz
COPY package*.json ./
RUN npm install
# Copiamos la carpeta del backend
COPY backend/ ./backend/
# Nos movemos a la carpeta del backend para que detecte el .env
WORKDIR /app/backend
EXPOSE 3000
CMD ["node", "server.js"]
