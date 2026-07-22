document.getElementById('ticketForm').addEventListener('submit', async (e) => {
  e.preventDefault();

  const nombre = document.getElementById('nombre').value;
  const centro = document.getElementById('centro').value;
  const falla = document.getElementById('falla').value;

  // Asumiendo que config.js está cargado en la vista HTML principal
  // API_URL_TICKETS ya debe estar definida globalmente ("http://172.31.45.101:3000/api/tickets")
  
  try {
      const response = await fetch(`${API_URL_TICKETS}/create`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ nombre, centro, falla })
      });

      const data = await response.json();

      if (response.ok) {
        const mensaje = `? Ticket creado con ID: ${data.id_ticket}\n?? Fecha: ${new Date(data.fecha_creacion).toLocaleString()}\n?? Status: ${data.status}`;
        document.getElementById('successMsg').innerText = mensaje;
        
        // Limpiar el formulario después de crear
        document.getElementById('ticketForm').reset();
        
        // Notificar al panel vía Socket.IO (si tienes el socket disponible aquí, de lo contrario el backend ya lo emite)
      } else {
        alert(data.message);
      }
  } catch (err) {
      alert("Error conectando con el servidor: " + err);
  }
});