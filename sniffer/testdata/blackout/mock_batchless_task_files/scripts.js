function atualizaRelogio() {
    setInterval(function() {
        $('#horaoficial').load('relogio'+'.php',{'act':'relogio'});
    }, 1000*60);
}

function validaForm(){
                //validar nome
                d = document.form;
                if (d.nome.value == ""){
                        alert("O campo " + d.nome.name + " deve ser preenchido!");
                        d.nome.focus();
                        return false;
                }
                
                
                //validar email
                if (d.email.value == ""){
                        alert("O campo " + d.email.name + " deve ser preenchido!");
                        d.email.focus();
                        return false;
                }
                //validar email(verificao de endereco eletronico)
                parte1 = d.email.value.indexOf("@");
                parte2 = d.email.value.indexOf(".");
                parte3 = d.email.value.length;
                if (!(parte1 >= 3 && parte2 >= 6 && parte3 >= 9)) {
                        alert("O campo " + d.email.name + " deve conter um e-mail válido!");
                        d.email.focus();
                        return false;
                }
                //validar assunto
                if (d.assunto.value == ""){
                        alert("O campo " + d.assunto.name + " deve ser preenchido!");
                        d.assunto.focus();
                        return false;
                }
                //validar mensagem
                if (d.mensagem.value == ""){
                        alert("O campo " + d.mensagem.name + " deve ser preenchido!");
                        d.mensagem.focus();
                        return false;
                }
                document.form.submit();
                return true;
                
        }
        
function openWindow(url)
{
    window.open(url, '_blank', 'height=580, width=770, toolbar=1, menubar=1, scrollbars=1');
}

function serverTime() { 
    var time = null; 
    $.ajax({url: 'sinc_cronometro.php', 
        async: false, dataType: 'text', 
        success: function(text) { 
            time = new Date(text); 
        }, error: function(http, message, exc) { 
            time = new Date(); 
    }}); 
    return time; 
}

function carregaVideo(nome)
{    
    var so = new SWFObject('player.swf','playerID','480','340','9');
    so.addParam('allowfullscreen','true');
    so.addParam('allowscriptaccess','always');
    so.addVariable('file', 'videos_content/'+nome+'.flv');
    //so.addVariable('image', 'videos_content/.jpg');
	so.addVariable('controlbar', 'over');
   so.addVariable('skin', 'skins/glow.zip');
    so.write('mediaplayer'+nome);
}

function insertSmiley(smiley)
{
    var currentText = document.getElementById("mensrec");
    
    var smileyWithPadding = " " + smiley + " ";
    currentText.value += smileyWithPadding;
    currentText.focus();

}

function loadTask(taskHash, ginHash) {
    $.fancybox.showActivity();
    $.ajax({
        url: 'ajax/loadtask.php',
        type: 'POST',
        data: {'task' : taskHash, 'gin' : ginHash},
        success: function(data){
            $('.lsrolagem').html(data);  
            $.fancybox.hideActivity();      
        }, error: function(data) {
            alert('Ocorreu um erro ao realizar esta tarefa. Tente novamente.');
            $.fancybox.hideActivity();   
        }
    });
}

function vergincana(gin) {
    $.fancybox({
		href : 'ajax/gincana.php?gin='+gin
    });
}

function loadNumber(ginHash) {
    var number = $("#filtronro").val();
    if(isNaN(number) || number == '') {
        alert("Digite um número válido!");
        return;
    }
    
    $.fancybox.showActivity();
    $.ajax({
        url: 'ajax/loadtask.php',
        type: 'POST',
        data: {'number' : number, 'gin' : ginHash },
        success: function(data){
            $('.lsrolagem').html(data);  
            $.fancybox.hideActivity();      
        }, error: function(data) {
            alert('Ocorreu um erro ao realizar esta tarefa. Tente novamente.');
            $.fancybox.hideActivity();   
        }
    });
}

function loadEtapa(etapaHash, gincana) {
    $.fancybox.showActivity();
    $.ajax({
        url: 'ajax/loadetapa.php',
        type: 'POST',
        data: {'etapa' : etapaHash, 'resposta' : $('#resposta' + etapaHash).val(), 'gincana' : gincana},
        success: function(data){
            if(data.indexOf('http://') == 0){
                window.location.href = data;
            } else{
                $('.etapaTarefa').html(data);  
                $.fancybox.hideActivity(); 
            }
        }, error: function(data) {
            alert('Resposta Incorreta. Tente novamente.');
            $.fancybox.hideActivity();   
        }
    });
}