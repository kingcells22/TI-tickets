document.getElementById('ticketForm').addEventListener('submit', async (e) => {
  e.preventDefault();

  const nombre = document.getElementById('nombre').value;
  const centro = document.getElementById('centro').value;
  const falla = document.getElementById('falla').value;

  const response = await fetch('http://172.31.25.2:3000/api/tickets/create', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ nombre, centro, falla })
  });

  const data = await response.json();

  if (response.ok) {
    const mensaje = `✅ Ticket creado con ID: ${data.id_ticket}
🕒 Fecha: ${new Date(data.fecha_creacion).toLocaleString()}
📄 Status: ${data.status}`;
    document.getElementById('successMsg').innerText = mensaje;
  } else {
    alert(data.message);
  }
});